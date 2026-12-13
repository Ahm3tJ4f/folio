# Comet

A small job queue for Go. It keeps every job in one SQLite file, so it
needs no server, and a crash loses nothing.

> [!TIP]
> Open a file, add a handler, and push jobs. That is the whole setup.

## Install

```sh
go get example.com/comet@latest
```

## Use

```go
q, err := comet.Open("jobs.db")
if err != nil {
	log.Fatal(err)
}
defer q.Close()

// Send each email at most three times.
q.Handle("email", sendEmail, comet.Retries(3))
q.Push("email", Email{To: "ada@example.com"})
```

## Options

| Option       | Default | What it does                        |
| ------------ | ------- | ----------------------------------- |
| `Retries(n)` | `0`     | Runs a failed job again, n times    |
| `Timeout(d)` | `30s`   | Stops a job that runs for too long  |
| `Workers(n)` | `4`     | Runs n jobs at the same time        |

## How it works

Comet writes a job to the file *before* it runs it. A worker takes the
oldest free job with one `UPDATE … RETURNING` statement, so two workers
never take the same job:

1. The worker marks the job as **taken**.
2. It runs the handler of the job.
3. It deletes the job, or puts it back with a delay.

> Small tools that do one thing well are easy to trust.

## Jobs at a set time

A job can wait for a time, or come back on a schedule:

```go
q.PushAt("report", Report{Week: 49}, time.Now().Add(24*time.Hour))
q.Every("cleanup", time.Hour, Cleanup{})
```

Comet checks for jobs that are due once a second. A job that is late
runs at once, and only once.

## Errors

A handler that returns an error fails the job. Comet waits before the
next attempt, and the wait doubles each time:

| Attempt | Wait  |
| ------- | ----- |
| 1       | 1 s   |
| 2       | 2 s   |
| 3       | 4 s   |

> [!WARNING]
> A job that panics fails like a job that returns an error. Comet logs
> the stack, and the worker keeps running.

## Roadmap

- [x] Retries with backoff
- [x] Jobs that run at a set time
- [ ] A page that shows the queue
- [ ] Priorities

## Questions

**Can two programs share a queue?** Yes. SQLite locks the file, and each
job goes to one worker only.

**How fast is it?** About 20,000 jobs a second on a laptop, with the
journal in WAL mode.
