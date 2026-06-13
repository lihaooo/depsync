/**
 * In-memory job store + SSE streaming.
 *
 * A job is an async background task that streams progress events to clients
 * via Server-Sent Events. The browser EventSource API only supports GET, so
 * jobs are created by POST (which returns a jobId) and consumed by
 * GET /api/jobs/:id/events.
 *
 * Bun adaptation: subscribers are thin { write, close } adapters over a
 * ReadableStream controller created by the server route.
 */

import type { Job, JobEvent, Subscriber } from "./types.js";

const jobs = new Map<string, Job>();
let counter = 0;

export function createJob(title: string): Job {
  counter++;
  const id = `job-${counter}-${Math.random().toString(36).slice(2, 8)}`;
  const job: Job = {
    id,
    title,
    events: [] as JobEvent[],
    subscribers: new Set<Subscriber>(),
    done: false,
    startedAt: Date.now(),
  };
  jobs.set(id, job);
  return job;
}

export function getJob(id: string): Job | undefined {
  return jobs.get(id);
}

/** Attach a writable subscriber to a job. Returns a cleanup function. */
export function subscribe(job: Job, sub: Subscriber): () => void {
  // Replay buffered events first.
  for (const ev of job.events) {
    sub.write(`event: ${ev.type}\ndata: ${JSON.stringify(ev.data)}\n\n`);
  }
  job.subscribers.add(sub);
  if (job.done) {
    // Terminal marker carries the authoritative summary so a late/replaying
    // client ends on correct counts even if tail frames were missed.
    sub.write(`event: done\ndata: ${JSON.stringify({ summary: job.summary ?? null })}\n\n`);
    sub.close();
    return () => {};
  }
  return () => {
    job.subscribers.delete(sub);
  };
}

/** Emit an event: buffer it and push to all live subscribers. */
export function emit(job: Job, type: string, data: unknown): void {
  const event: JobEvent = { type, data };
  job.events.push(event);
  if (type === "summary") job.summary = data as Job["summary"];
  const payload = `event: ${type}\ndata: ${JSON.stringify(data)}\n\n`;
  for (const sub of job.subscribers) {
    try {
      sub.write(payload);
    } catch {
      /* client disconnected */
    }
  }
}

/** Mark a job complete and close all live subscribers. */
export function finish(job: Job): void {
  job.done = true;
  const donePayload = `event: done\ndata: ${JSON.stringify({ summary: job.summary ?? null })}\n\n`;
  for (const sub of job.subscribers) {
    try {
      sub.write(donePayload);
      sub.close();
    } catch {
      /* ignore */
    }
  }
  job.subscribers.clear();
}

/** Clean up old finished jobs to bound memory. */
export function gcJobs(maxAgeMs = 5 * 60 * 1000): void {
  const now = Date.now();
  for (const [id, job] of jobs) {
    if (job.done && now - job.startedAt > maxAgeMs) jobs.delete(id);
  }
}
