package bot

import (
	"testing"

	tele "gopkg.in/telebot.v4"
)

func TestRegisterMessageHandler_ProcessesEachMessageOnce(t *testing.T) {
	t.Parallel()

	var origin = &tele.MessageOrigin{}

	for name, tc := range map[string]struct {
		give *tele.Message
	}{
		"plain text":           {give: &tele.Message{ID: 1, Text: "https://example.com/video"}},
		"reply":                {give: &tele.Message{ID: 2, Text: "https://example.com/video", ReplyTo: &tele.Message{ID: 1}}},
		"forwarded text":       {give: &tele.Message{ID: 3, Text: "https://example.com/video", Origin: origin}},
		"forwarded reply text": {give: &tele.Message{ID: 4, Text: "https://example.com/video", Origin: origin, ReplyTo: &tele.Message{ID: 1}}},
		"forwarded video":      {give: &tele.Message{ID: 5, Caption: "https://example.com/video", Origin: origin, Video: &tele.Video{}}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			client, err := tele.NewBot(tele.Settings{Offline: true, Synchronous: true})
			if err != nil {
				t.Fatal(err)
			}

			var calls int

			registerMessageHandler(client, func(tele.Context) error { calls++; return nil })

			client.ProcessUpdate(tele.Update{ID: 1, Message: tc.give})

			if calls != 1 {
				t.Fatalf("handler called %d times, want exactly 1", calls)
			}
		})
	}
}
