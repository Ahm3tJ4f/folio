# Plan: faster search

## Problem

Search takes 2.4 s on a large project. The index is rebuilt from zero
each time a file changes, so a busy project rebuilds it again and again.

## Approach

1. Keep the index on disk, with the time each file changed.
2. On a change, update only the entries of that file.
3. Rebuild from zero only when the format of the index changes.

## Risks

| Risk                        | Plan                                  |
| --------------------------- | ------------------------------------- |
| The index and the files differ | Check the times of the files at start |
| The index file gets large   | Compact it when half of it is old     |

## Steps

- [ ] Add the index file
- [ ] Update one file at a time
- [ ] Measure again
