# Outbound notifications

Standalone bots can send a short message to a notification endpoint. Supply `NOTIFY_WEBHOOK_URL` as a secret. Preview runs skip notifications as well as GitHub writes.

```sh
NOTIFY_WEBHOOK_URL=https://hooks.slack.com/services/T.../B.../xxx
# or a discord webhook — both payload shapes are sent, both platforms accept
```

The helper logs delivery failures without printing the webhook URL. Notification failures do not fail the bot. These events send a message.

- **auto-merger** — every successful merge
- **stale-bot** — every auto-close

Adding it to another bot is one line where the action happens. It's
deliberately opt-in per deployment — noisy bots are worse than quiet ones.
