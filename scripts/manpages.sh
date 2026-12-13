#!/bin/sh
# Writes the manual page of folio to manpages/, for the archives and the
# packages of a release.
set -e
rm -rf manpages
mkdir manpages
go run ./cmd/folio man | gzip -c -9 >manpages/folio.1.gz
