// Package alert sends a short message to the user, outside of Tapal.
package alert

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/bhupendpatil/tapal/internal/post"
)

// To sends messages to a web address: a Discord or Slack webhook, or anything that takes plain text, such as an ntfy topic.
// The address is a secret, because whoever has it can send there, so no error contains it.
// A post.RetryLater means that the message certainly did not arrive. After any other error it may have.
func To(address string) (func(context.Context, string) error, error) {
	u, err := url.Parse(address)
	if err != nil || u.Scheme != "https" && u.Scheme != "http" || u.Host == "" {
		return nil, errors.New("TAPAL_ALERT_URL in .env is not a web address: it starts with https://")
	}
	field := ""
	switch host := u.Hostname(); {
	case host == "discord.com" || host == "discordapp.com":
		field = "content"
	case host == "hooks.slack.com":
		field = "text"
	}
	client := post.NewClient()
	return func(ctx context.Context, text string) error {
		ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
		defer cancel()
		kind, body := "text/plain; charset=utf-8", text
		if field != "" {
			data, err := json.Marshal(map[string]string{field: text})
			if err != nil {
				return err
			}
			kind, body = "application/json", string(data)
		}
		req, err := http.NewRequestWithContext(ctx, "POST", address, strings.NewReader(body))
		if err != nil {
			return errors.New("the alert address cannot be used")
		}
		req.Header.Set("Content-Type", kind)
		res, err := client.Do(req)
		if err != nil {
			return post.SendError("the alert address", post.WithoutURL(err))
		}
		res.Body.Close()
		if res.StatusCode/100 != 2 {
			err := fmt.Errorf("the alert address answered %d", res.StatusCode)
			if res.StatusCode < 500 {
				return post.RetryLater{Reason: err.Error()}
			}
			return err
		}
		return nil
	}, nil
}
