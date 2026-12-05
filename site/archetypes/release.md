---
title: "StealthVault {{ strings.TrimPrefix "vault-" .File.ContentBaseName }}"
date: {{ .Date }}
draft: true
release_url: https://github.com/Donnywork/StealthVault/releases/tag/vault-v{{ strings.TrimPrefix "vault-" .File.ContentBaseName }}
---

<!-- Summarize user-visible changes and any upgrade steps. -->

{{< release-card >}}

## Verify your download

Download `SHA256SUMS` and `SHA256SUMS.asc` from this release. Check the release key fingerprint through an independently trusted channel. Run `gpg --verify SHA256SUMS.asc SHA256SUMS`, then compare your package with its entry in the verified list.

<!-- Replace the line below with the exact published SHA256SUMS entries before removing draft status. -->
```checksums {algo="sha256" group="auto"}
PASTE_PUBLISHED_SHA256SUMS_HERE
```
