# own <dir> copies into <dir> each built-in definition this chart may write: one
# missing from the cluster, or one that is this chart's. A definition is the
# chart's when this release made it, through this chart's Job or, before 0.8,
# as a Helm template of this release, and no other field manager owns any of it
# but its status (the KubeVela controller writes only status). One another
# installer wrote or touched (KubeVela's chart, an addon, a kubectl edit) is
# left as it is, so a cluster running KubeVela keeps KubeVela's steps. With
# "present", a missing definition is skipped too.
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
    # keep.sh's helm.sh/resource-policy annotation, and the annotations map's own
    # marker beside it, are the chart's; any other "." marker is ownership.
    verdict=$(printf '%s' "$live" | jq -r --arg me "$FIELD_MANAGER" \
      --arg release "$RELEASE_NAME" --arg namespace "$CONTROLLER_NAMESPACE" '
      (.metadata.annotations // {}) as $a
      | ($a["meta.helm.sh/release-name"] == $release and $a["meta.helm.sh/release-namespace"] == $namespace) as $templated
      | ([$me] + (if $templated then ["helm"] else [] end)) as $ours
      | ([.metadata.managedFields[]?
          | select(.manager as $m | $ours | index($m) | not)
          | select([.fieldsV1 // {} | paths(type == "object" and length == 0)
              | select(.[0] != "f:status"
                and . != ["f:metadata", "f:annotations", "."]
                and . != ["f:metadata", "f:annotations", "f:helm.sh/resource-policy"])] | length > 0)
          | .manager] | unique) as $others
      | if ($others | length) > 0 then $others | join(", ")
        elif $templated or any(.metadata.managedFields[]?; .manager == $me) then ""
        else "another installer" end')
    if [ -n "$verdict" ]; then
      echo "Leaving $(printf '%s' "$live" | jq -r '.metadata.name'), written by $verdict"
      continue
    fi
    cp "$f" "$1/"
  done
}
