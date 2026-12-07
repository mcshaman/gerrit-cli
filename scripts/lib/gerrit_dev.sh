# shellcheck shell=bash
# Settings for the development Gerrit: the compose files and project, the ports, and the
# folder in .gerrit-dev/ (gitignored) that holds the instance's SSH key, ssh config and
# gerrit config file.
# Sourced, not run. Expects PROJECT_DIR to be set and to be the current directory.
#
# GERRIT_DEV_PROJECT, GERRIT_HTTP_PORT and GERRIT_SSH_PORT run another instance beside the
# default one (scripts/itest.sh does, so tests never touch yours).

export COMPOSE_FILE='docker/docker-compose.yml:testing/gerrit-seed.yml'
export COMPOSE_PROJECT_NAME="${GERRIT_DEV_PROJECT:-gerrit-cli-dev}"
export GERRIT_HTTP_PORT="${GERRIT_HTTP_PORT:-18080}"
export GERRIT_SSH_PORT="${GERRIT_SSH_PORT:-29419}"
readonly state_dir="$PROJECT_DIR/.gerrit-dev/$COMPOSE_PROJECT_NAME"
# The gerrit config file pointing at this instance: GERRIT_CONFIG=$config_file.
# shellcheck disable=SC2034 # used by the scripts that source this file
readonly config_file="$state_dir/config.yaml"
# The admin SSH key the gerrit-seed service registers (testing/gerrit-seed.yml).
export GERRIT_SEED_SSH_KEY="$state_dir/id_ed25519.pub"
