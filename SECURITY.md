# Security

box draws cards that another program prints, and starts the commands those
cards and your board file name. It has no server and makes no network call.
These count as security issues: card text that sends an escape sequence to
your terminal, card data that ends up in a shell line, a link that opens
anything but http or https, or `box rex install` changing a file it did not
write.

## Reporting a vulnerability

Use GitHub's private vulnerability reporting: open the Security tab of this
repository and choose "Report a vulnerability". That keeps the details out of
the public issue list until a fix has shipped.

Include the output of `box version -o json` and steps to reproduce.

## What to expect

This is a one-person project. Reports get an acknowledgement within a week.
Fixes ship as a normal release, with a line in `CHANGELOG.md`.

## Supported versions

Only the latest release gets fixes. Releases are tagged `vX.Y.Z`.
