# Helping with hostQ

Thank you for looking. Trying hostQ on a spare server and telling what went wrong
helps the most.

## Something is broken

[Open an issue](https://github.com/DreamyMonk/hostQ/issues/new/choose). **Help &
Diagnostics** in the panel makes a report without private data that you can add.

**Security problems never go into an issue.** Report them privately, as
[SECURITY.md](SECURITY.md) says.

## You want to change something

1. For anything bigger than a small fix, open an issue first, so that nobody works
   for nothing. hostQ stays small on purpose: no email hosting, billing, Docker,
   Node.js apps or several servers.
2. Make your change on a branch of `beta`, and open the pull request against `beta`.
3. Say what you tested, and on which system.

```bash
go vet ./...
go test ./...
GOOS=linux go build .
```

GitHub runs the same checks, and also with Go 1.18, so newer language features do
not work. The README tells [how to start the panel on your own computer](README.md#development),
and [docs/STRUCTURE.md](docs/STRUCTURE.md) which file does what.

## What a change should look like

- One thing per pull request, with a test that fails without it.
- No new dependencies and no build step for the pages. The panel is one Go program.
- Nothing may contact another server unless the administrator asked for it.
- What a website or customer sends is never trusted, and their code never runs as root.
- Text in the panel uses short, plain words.
- AI tools are fine; much of hostQ is written with one. You still answer for what
  you send, so read it and try it first.

Your change is published under the licence of hostQ, the [AGPL-3.0](LICENSE).
