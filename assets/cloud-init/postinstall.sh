#!/bin/sh
set -eu

# only the first boot needs cloud-init: later runs fail because it reads the local address of the GRE tunnels as a duplicate MAC
# the status is an error on servers where such a run already failed
cloud-init status --wait || true
touch /etc/cloud/cloud-init.disabled
