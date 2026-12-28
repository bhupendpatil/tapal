package schedule

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/bhupendpatil/tapal/internal/media"
	"github.com/bhupendpatil/tapal/internal/post"
	"github.com/bhupendpatil/tapal/internal/store"
)

func (s *Scheduler) prepare(id int64) {
	job, tries, err := s.load(id)
	if err != nil {
		s.save(id, `UPDATE targets SET status = ?, error = ?, prep = '' WHERE id = ? AND prep = 'preparing'`, store.Failed, "Tapal could not read this post: "+err.Error(), id)
		return
	}
	if job.Prep != "preparing" || job.Claimed != job.Revision {
		return // changed since it was claimed
	}
	// Every save names the revision, so work on an old version of the post is thrown away.
	const mine = ` WHERE id = ? AND post_id = ? AND prep = 'preparing' AND prep_revision = ?`
	job.Keep = func(state string) error {
		// Not saved again later, because a newer state may be there by then.
		if saved, err := s.exec(`UPDATE targets SET prep_state = ?`+mine, state, id, job.Post, job.Revision); err != nil {
			return err
		} else if !saved {
			return post.ErrChanged
		}
		return nil
	}
	started := s.Now()
	stop := s.stopping()
	err = guard(stop, PrepareTimeout, func(ctx context.Context) error {
		if job.Part > 0 && job.RemoteID == "" {
			return post.Rejected{Reason: store.NoLink} // or it would start a new chain
		}
		remove, err := s.addFiles(&job, true)
		if err != nil {
			return err
		}
		defer remove()
		return s.Pub.Prepare(ctx, job)
	})
	if err != nil {
		if stop.Err() != nil {
			return // cut off by a stop: Recover starts it again
		}
		var no post.Rejected
		var later post.RetryLater
		if !errors.As(err, &no) && !errors.As(err, &later) {
			err = post.RetryLater{Reason: "Getting this ready did not work: " + err.Error(), After: time.Duration((tries+1)*(tries+1)) * time.Minute}
		}
		tries++
		if s.Now().Before(job.Due) {
			tries = min(tries, MaxTries-1) // there is time, so an internet outage now must not end it
		}
		status, msg, next := s.outcome(err, tries, "")
		s.save(id, `UPDATE targets SET status = ?, error = ?, tries = ?, next_try = ?, prep = ''`+mine, status, msg, tries, next, id, job.Post, job.Revision)
		return
	}
	// next_try is now, so a post whose upload took long is sent late instead of being called missed.
	next := s.Now()
	// Longer than Prepare may take means the computer was asleep, and then the usual rule for late posts applies.
	// Round takes the clock on the wall, because the other one stops during sleep.
	slept := next.Round(0).Sub(started.Round(0)) > PrepareTimeout+time.Minute
	if slept {
		next = job.Due
	}
	if !s.save(id, `UPDATE targets SET prep = 'ready', error = '', tries = 0, next_try = ?`+mine, next.UnixMilli(), id, job.Post, job.Revision) || stop.Err() != nil || slept {
		return
	}
	due, err := s.ClaimDue(id)
	if err != nil {
		log.Printf("target %d stays ready for the next look: %v", id, err)
	}
	for _, id := range due {
		s.send(id)
	}
}

// addFiles fills in job.CoverFile, and job.Files if asked, and converts the pictures that the platform would not take.
func (s *Scheduler) addFiles(job *post.Job, withMedia bool) (remove func(), err error) {
	var files []post.File
	if withMedia {
		if files, err = s.Store.Files(s.MediaDir, job.Media); err != nil {
			return nil, err
		}
	}
	var cover []post.File
	// Without files, it is the picture of a link, which only LinkedIn takes. Elsewhere it must not stop the post.
	if linkedIn := job.Platform == "li" || job.Platform == "lp"; job.Options.Cover != 0 && (linkedIn || len(job.Media) > 0) {
		if cover, err = s.Store.Files(s.MediaDir, []int64{job.Options.Cover}); err != nil {
			return nil, err
		}
	}
	dir, err := os.MkdirTemp("", "tapal-")
	if err != nil {
		return nil, err
	}
	remove = func() { os.RemoveAll(dir) }
	kept := false
	defer func() {
		if !kept { // also after a crash in a picture library
			os.RemoveAll(dir) // not remove, which is nil after an error
		}
	}()
	media.OnePicture.Lock()
	defer media.OnePicture.Unlock()
	if media.IsCarousel(job.Platform, job.Options, files) {
		path, err := carouselFile(dir, files)
		job.Files, kept = []string{path}, err == nil
		return remove, err
	}
	l := media.Platforms[job.Platform]
	for i, f := range slices.Concat(files, cover) {
		path := f.Path
		if f.Kind == "image" {
			ok, err := l.Fits(f)
			most := l.ImageSize
			if i == len(files) && strings.HasPrefix(l.Name, "LinkedIn") {
				most = 2 * media.Mb // LinkedIn's limit for a cover
				ok = ok && f.Ext == ".jpg" && f.Size <= most
			}
			if err == nil && !ok {
				var data []byte
				if data, _, err = media.ToJPEG(f.Path, most); err == nil {
					path = filepath.Join(dir, fmt.Sprintf("%d.jpg", i+1))
					err = os.WriteFile(path, data, 0o600)
				}
			}
			if err != nil {
				return nil, pictureError(fmt.Errorf("picture %d could not be converted for %s: %w", i+1, l.Name, err))
			}
		}
		if i < len(files) {
			job.Files = append(job.Files, path)
		} else {
			job.CoverFile = path
		}
	}
	kept = true
	return remove, nil
}

// notSent is for a problem before the platform was asked anything, so the post can safely be tried again.
func notSent(err error) error {
	var no post.Rejected
	if errors.As(err, &no) {
		return err
	}
	return post.RetryLater{Reason: "Getting this ready did not work: " + err.Error(), After: time.Minute}
}

// pictureError gives up on a picture that cannot be used. Trying again only helps when the disk was the problem.
func pictureError(err error) error {
	var disk *fs.PathError
	if errors.As(err, &disk) {
		return err
	}
	return post.Rejected{Reason: "This was not sent: " + err.Error()}
}

func carouselFile(dir string, files []post.File) (string, error) {
	f, err := os.Create(filepath.Join(dir, "carousel.pdf"))
	if err != nil {
		return "", err
	}
	paths := make([]string, len(files))
	for i, m := range files {
		paths[i] = m.Path
	}
	err = media.WriteCarousel(f, paths)
	info, statErr := f.Stat()
	if err = errors.Join(err, statErr, f.Close()); err != nil {
		return "", pictureError(fmt.Errorf("the LinkedIn carousel could not be made: %w", err))
	}
	if info.Size() > media.MaxPDF {
		return "", post.Rejected{Reason: "This carousel is over 100 MB, which is LinkedIn's limit. Use fewer or smaller photos."}
	}
	return f.Name(), nil
}
