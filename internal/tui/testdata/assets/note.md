# Plan: faster search

## Problem

Search takes 2.4 s on a large project. The index is rebuilt from zero each
time a file changes, so a busy project rebuilds it again and again.

The cost grows with the project. On the largest repo, one save can keep a
core busy for a whole second, and the editor feels slow.

## Risks

| Risk                           | Plan                          |
| ------------------------------ | ----------------------------- |
| The index and the files differ | Check the times at start      |
| The index file gets large      | Compact it when half is old   |

## Steps

- [ ] Keep the index on disk
- [ ] Update one file at a time
