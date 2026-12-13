#!/bin/sh
# Writes the shell completions of folio to completions/, for the archives
# and the packages of a release.
set -e
rm -rf completions
mkdir completions
for sh in bash zsh fish; do
	go run ./cmd/folio completion "$sh" >"completions/folio.$sh"
done
