#!/bin/bash
set -e

/usr/lib/frr/docker-start &
/usr/sbin/sshd -D -e
