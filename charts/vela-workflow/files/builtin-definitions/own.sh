# own <dir> copies into <dir> each built-in definition this chart may write: one
# missing from the cluster, or one whose spec has no field manager but this
# chart's. One another installer wrote (KubeVela's chart, an addon) is left as
# it is, so a cluster running KubeVela keeps KubeVela's steps. With "present",
# a missing definition is skipped too.
own() {
  mkdir -p "$1"
  for f in /definitions/*.yaml; do
    [ -e "$f" ] || continue
    if ! live=$(kubectl get -f "$f" --ignore-not-found --show-managed-fields -o json); then
      echo "Can't read the definition in $(basename "$f")" >&2
      return 1
    fi
    if [ -z "$live" ]; then
      [ "${2:-}" = present ] || cp "$f" "$1/"
      continue
    fi
    others=$(printf '%s' "$live" | jq -r --arg me "$FIELD_MANAGER" \
      '[.metadata.managedFields[]? | select(.fieldsV1["f:spec"] != null) | .manager | select(. != $me)] | unique | join(", ")')
    mine=$(printf '%s' "$live" | jq -r --arg me "$FIELD_MANAGER" \
      '[.metadata.managedFields[]? | select(.manager == $me)] | length')
    if [ -n "$others" ] || [ "$mine" = 0 ]; then
      echo "Leaving $(printf '%s' "$live" | jq -r '.metadata.name'), written by ${others:-another installer}"
      continue
    fi
    cp "$f" "$1/"
  done
}
