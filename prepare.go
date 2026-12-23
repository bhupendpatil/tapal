package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"slices"
	"time"
)

func (s *Scheduler) prepare(id int64) {
	job, tries, err := s.load(id)
	if err != nil {
		s.save(id, `UPDATE targets SET status = ?, error = ?, prep = '' WHERE id = ? AND prep = 'preparing'`, failed, "Tapal could not read this post: "+err.Error(), id)
		return
	}
	if job.prep != "preparing" || job.claimed != job.revision {
		return // changed since it was claimed
	}
	// Every save names the revision, so work on an old version of the post is thrown away.
	const mine = ` WHERE id = ? AND post_id = ? AND prep = 'preparing' AND prep_revision = ?`
	job.Keep = func(state string) error {
		if !s.save(id, `UPDATE targets SET prep_state = ?`+mine, state, id, job.post, job.revision) {
			return errChanged
		}
		return nil
	}
	started := s.now()
	stop := s.stop
	if stop == nil {
		stop = context.Background()
	}
	err = guard(stop, prepareTimeout, func(ctx context.Context) error {
		remove, err := s.addFiles(&job)
		if err != nil {
			return err
		}
		defer remove()
		return s.pub.Prepare(ctx, job)
	})
	if err != nil {
		if stop.Err() != nil {
			return // cut off by a stop: Recover starts it again
		}
		var no Rejected
		var later RetryLater
		if !errors.As(err, &no) && !errors.As(err, &later) {
			err = RetryLater{"Getting this ready did not work: " + err.Error(), time.Duration((tries+1)*(tries+1)) * time.Minute}
		}
		tries++
		if s.now().Before(job.due) {
			tries = min(tries, maxTries-1) // there is time, so an internet outage now must not end it
		}
		status, msg, next := s.outcome(err, tries, "")
		s.save(id, `UPDATE targets SET status = ?, error = ?, tries = ?, next_try = ?, prep = ''`+mine, status, msg, tries, next, id, job.post, job.revision)
		return
	}
	// next_try is now, so a post whose upload took long is sent late instead of being called missed.
	next := s.now()
	// Longer than Prepare may take means the computer was asleep, and then the usual rule for late posts applies.
	// Round takes the clock on the wall, because the other one stops during sleep.
	slept := next.Round(0).Sub(started.Round(0)) > prepareTimeout+time.Minute
	if slept {
		next = job.due
	}
	if !s.save(id, `UPDATE targets SET prep = 'ready', error = '', tries = 0, next_try = ?`+mine, next.UnixMilli(), id, job.post, job.revision) || stop.Err() != nil || slept {
		return
	}
	due, err := s.claimDue(id)
	if err != nil {
		log.Printf("target %d stays ready for the next look: %v", id, err)
	}
	for _, id := range due {
		s.send(id)
	}
}

// addFiles fills in job.Files and job.CoverFile, and converts the pictures that the platform would not take.
func (s *Scheduler) addFiles(job *Job) (remove func(), err error) {
	files, err := s.store.files(s.mediaDir, job.Media)
	if err != nil {
		return nil, err
	}
	var cover []mediaFile
	if job.Options.Cover != 0 {
		if cover, err = s.store.files(s.mediaDir, []int64{job.Options.Cover}); err != nil {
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
			remove()
		}
	}()
	onePicture.Lock()
	defer onePicture.Unlock()
	if isCarousel(job.Platform, job.Options, files) {
		path, err := carouselFile(dir, files)
		job.Files, kept = []string{path}, err == nil
		return remove, err
	}
	l := platforms[job.Platform]
	for i, f := range slices.Concat(files, cover) {
		path := f.path
		if f.kind == "image" {
			ok, err := l.fits(f)
			if err == nil && !ok {
				var data []byte
				if data, _, err = toJPEG(f.path, l.imageSize); err == nil {
					path = filepath.Join(dir, fmt.Sprintf("%d.jpg", i+1))
					err = os.WriteFile(path, data, 0o600)
				}
			}
			if err != nil {
				return nil, pictureError(fmt.Errorf("picture %d could not be converted for %s: %w", i+1, l.name, err))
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

// pictureError gives up on a picture that cannot be used. Trying again only helps when the disk was the problem.
func pictureError(err error) error {
	var disk *fs.PathError
	if errors.As(err, &disk) {
		return err
	}
	return Rejected{"This was not sent: " + err.Error()}
}

func carouselFile(dir string, files []mediaFile) (string, error) {
	f, err := os.Create(filepath.Join(dir, "carousel.pdf"))
	if err != nil {
		return "", err
	}
	paths := make([]string, len(files))
	for i, m := range files {
		paths[i] = m.path
	}
	err = writeCarousel(f, paths)
	info, statErr := f.Stat()
	if err = errors.Join(err, statErr, f.Close()); err != nil {
		return "", pictureError(fmt.Errorf("the LinkedIn carousel could not be made: %w", err))
	}
	if info.Size() > maxPDF {
		return "", Rejected{"This carousel is over 100 MB, which is LinkedIn's limit. Use fewer or smaller photos."}
	}
	return f.Name(), nil
}
