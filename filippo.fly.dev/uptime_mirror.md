---
title: Mirror Uptime Monitoring
canonical: https://uptime.geomys.org/mirror/
---

# Mirror Uptime Monitoring

This is a little service that exercises the endpoints of a
[tlog-mirror](https://c2sp.org/tlog-mirror) to help monitor its uptime.

It uses the issuance log of a test [MTC](https://c2sp.org/mtc-tlog) CA, which
has three entries of type `null_entry` and this checkpoint, which never changes

    oid/1.3.6.1.4.1.66252.129.1.0.1
    3
    8yDQAFHLnsABeNlvq2/R+EUx+NHgJMq/3X8yyi41H0s=

The checkpoint is signed by the CA cosigner `oid/1.3.6.1.4.1.66252.129.1`,
whose key was destroyed. The log is served at

    https://uptime.geomys.org/mirror/ca/1/

A mirror can be configured with the following log list

    https://uptime.geomys.org/mirror/log-list

or with this `cosigners.json` entry

    {
      "friendly_name": "uptime.geomys.org Mirror Test CA",
      "base_id": "66252.129.1",
      "base_url": "https://uptime.geomys.org/mirror/ca",
      "type": "ISSUER",
      "key_sha256": "5f4d09862408a6fdc2d0a8a8f8fd286c82e64ba7e23c6e4c67cb1f3d31888220",
      "min_log_number": 1
    }

and the key in

    https://uptime.geomys.org/mirror/cosigners.pem

To run a check, request /mirror/check/ followed by the vkey of the mirror cosigner,
truncated to the name and key hash, e.g.

    https://uptime.geomys.org/mirror/check/oid/1.3.6.1.4.1.99999.1+d2982f98

The vkey must be one of the known vkeys listed below.

Each check sends an add-entries request with no entries, which makes the mirror
cosign the checkpoint again, and then a sign-subtree request. The first check
also submits the checkpoint and uploads the three entries.

Both signatures are verified, the cosignature is checked for freshness, and the
response is

    mirror signatures valid, timestamp 1757980800

The known mirrors are

<!-- known-mirrors -->

To add a mirror to the list, [open a pull request](https://github.com/FiloSottile/mostly-harmless/blob/main/filippo.fly.dev/uptime_mirror.go).

There is also a CT uptime monitoring service at
[https://uptime.geomys.org/ct/](https://uptime.geomys.org/ct/) and a witness
monitoring service at [https://uptime.geomys.org/witness/](https://uptime.geomys.org/witness/).
