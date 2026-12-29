#!/usr/bin/env bash
# Applies the global custom instructions, skills and subagents under agent/ to an Azure SRE Agent through its data plane.
# Idempotent: every resource is created with PUT, so re-running with unchanged files changes nothing.
#
# Required environment: SUBSCRIPTION_ID, RESOURCE_GROUP, AGENT_NAME.
# Optional environment: AGENT_DIR, SRE_AGENT_ARM_API_VERSION, SRE_AGENT_DATA_PLANE_AUDIENCE,
#                       SRE_AGENT_MAX_ATTEMPTS, SRE_AGENT_RETRY_SLEEP.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
AGENT_DIR="${AGENT_DIR:-${SCRIPT_DIR}/../agent}"
ARM_API_VERSION="${SRE_AGENT_ARM_API_VERSION:-2025-05-01-preview}"
DATA_PLANE_AUDIENCE="${SRE_AGENT_DATA_PLANE_AUDIENCE:-https://azuresre.dev}"
MAX_ATTEMPTS="${SRE_AGENT_MAX_ATTEMPTS:-12}"
RETRY_SLEEP="${SRE_AGENT_RETRY_SLEEP:-15}"

# Maps a subagent YAML definition (snake_case) to the data-plane ExtendedAgent payload.
SUBAGENT_JQ_FILTER='{
  name: .name,
  type: "ExtendedAgent",
  tags: [],
  properties: {
    description: (.description // ""),
    instructions: (.system_prompt // ""),
    handoffDescription: (.handoff_description // ""),
    handoffs: (.handoffs // []),
    tools: (.tools // []),
    temperature: (.temperature // 0.2),
    enableSkills: (.enable_skills // false),
    allowedSkills: (.allowed_skills // []),
    mcpTools: (.mcp_tools // [])
  }
}'

die() { printf 'configure-agent: %s\n' "$*" >&2; exit 1; }
log() { printf 'configure-agent: %s\n' "$*" >&2; }

check_prerequisites() {
  : "${SUBSCRIPTION_ID:?SUBSCRIPTION_ID is required}"
  : "${RESOURCE_GROUP:?RESOURCE_GROUP is required}"
  : "${AGENT_NAME:?AGENT_NAME is required}"

  local cmd
  for cmd in az curl jq python3; do
    command -v "${cmd}" >/dev/null 2>&1 || die "required command not found: ${cmd}"
  done
  python3 -c 'import yaml' 2>/dev/null || die "python3 with PyYAML is required to read subagent definitions"
}

# Prints the agent's data-plane endpoint, read from its ARM resource.
get_agent_endpoint() {
  local agent_id="/subscriptions/${SUBSCRIPTION_ID}/resourceGroups/${RESOURCE_GROUP}/providers/Microsoft.App/agents/${AGENT_NAME}"
  local endpoint
  endpoint="$(az rest --method GET \
    --url "https://management.azure.com${agent_id}?api-version=${ARM_API_VERSION}" \
    --query properties.agentEndpoint --output tsv)" || die "could not read the agent from ARM"
  [[ -n "${endpoint}" ]] || die "the agent has no data-plane endpoint yet"
  printf '%s' "${endpoint%/}"
}

# Writes a curl header file holding a fresh data-plane bearer token. The token never reaches stdout or argv.
write_auth_header() {
  local token
  token="$(az account get-access-token --resource "${DATA_PLANE_AUDIENCE}" --query accessToken --output tsv)" \
    || die "could not get a data-plane token; the deployer needs the SRE Agent Administrator role"
  printf 'Authorization: Bearer %s\n' "${token}" > "${HEADER_FILE}"
}

# PUTs a JSON body to the data plane, retrying while the agent is still provisioning.
put_with_retry() {
  local path="$1" body="$2" attempt=1 code

  while true; do
    write_auth_header
    code="$(curl -sS -o "${BODY_FILE}" -w '%{http_code}' -X PUT \
      -H "@${HEADER_FILE}" -H 'Content-Type: application/json' \
      --data "${body}" "${ENDPOINT}${path}" || true)"

    if [[ "${code}" == 2* ]]; then
      log "applied ${path}"
      return 0
    fi
    # A 400 is a validation error that retrying cannot fix.
    [[ "${code}" != 400 ]] || die "PUT ${path} was rejected (HTTP 400): $(head -c 600 "${BODY_FILE}")"
    (( attempt < MAX_ATTEMPTS )) || die "PUT ${path} failed with HTTP ${code} after ${attempt} attempts"
    log "PUT ${path} returned HTTP ${code}; retrying in ${RETRY_SLEEP}s (${attempt}/${MAX_ATTEMPTS})"
    sleep "${RETRY_SLEEP}"
    attempt=$((attempt + 1))
  done
}

# Reads the single-line "description:" value from a SKILL.md front matter.
skill_description() {
  sed -n 's/^description: *//p' "$1" | head -n1
}

apply_skills() {
  local skills_dir="${AGENT_DIR}/skills" dir name file description body
  [[ -d "${skills_dir}" ]] || die "skills directory not found: ${skills_dir}"

  for dir in "${skills_dir}"/*/; do
    name="$(basename "${dir}")"
    file="${dir}SKILL.md"
    [[ -f "${file}" ]] || die "missing ${file}"
    description="$(skill_description "${file}")"

    body="$(jq -n --arg name "${name}" --arg description "${description:-${name}}" --rawfile content "${file}" '{
      name: $name,
      type: "Skill",
      tags: [],
      properties: {
        name: $name,
        description: $description,
        tools: [],
        skillContent: $content,
        additionalFiles: []
      }
    }')"
    put_with_retry "/api/v2/extendedAgent/skills/${name}" "${body}"
  done
}

apply_custom_instructions() {
  local file="${AGENT_DIR}/custom-instructions.md" body
  [[ -s "${file}" ]] || die "missing or empty ${file}"
  body="$(jq -n --rawfile instructions "${file}" '{instructions: $instructions}')"
  put_with_retry "/api/v2/agent/customInstructions" "${body}"
}

yaml_to_json() {
  python3 -c 'import json, sys, yaml; print(json.dumps(yaml.safe_load(open(sys.argv[1]))))' "$1"
}

apply_subagents() {
  local subagents_dir="${AGENT_DIR}/subagents" file json name body
  compgen -G "${subagents_dir}/*.yaml" >/dev/null || die "no subagent definitions in ${subagents_dir}"

  for file in "${subagents_dir}"/*.yaml; do
    json="$(yaml_to_json "${file}")" || die "could not parse ${file}"
    name="$(jq -er '.name' <<< "${json}")" || die "subagent ${file} has no name"
    body="$(jq -c "${SUBAGENT_JQ_FILTER}" <<< "${json}")"
    put_with_retry "/api/v2/extendedAgent/agents/${name}" "${body}"
  done
}

main() {
  check_prerequisites
  HEADER_FILE="$(mktemp)"
  BODY_FILE="$(mktemp)"
  chmod 600 "${HEADER_FILE}"
  trap 'rm -f "${HEADER_FILE}" "${BODY_FILE}"' EXIT
  ENDPOINT="$(get_agent_endpoint)"
  apply_custom_instructions
  apply_skills
  apply_subagents
  log "agent configuration applied to ${AGENT_NAME}"
}

main "$@"
