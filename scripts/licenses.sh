#!/bin/bash
# Prints the license texts of everything built into PageDock, read from the Go modules that the helper uses.
# build-app.sh puts them in the app, because the licenses ask for their text to come with each copy.
set -euo pipefail
cd "$(dirname "$0")/../daemon"
export LC_ALL=C CGO_ENABLED=0 GOOS=darwin
names='licen[sc]e|copying|notice|copyright|unlicense|patents'

show() { # title, source, files
  printf '\n%s\n%s\n%s\n' "$(printf '=%.0s' {1..80})" "$1" "Source: $2"
  shift 2
  for file in "$@"; do printf '\n'; tr -d '\r' < "$file"; printf '\n'; done
}

echo "PageDock includes the software below. Each project's license applies to its own code."
show "Go standard library and runtime, $(go env GOVERSION)" https://go.dev "$(go env GOROOT)/LICENSE"

# These go into the pages that PageDock makes from React code.
for name in "react:React, react-dom and scheduler:https://github.com/facebook/react" "tailwind:Tailwind CSS:https://tailwindcss.com" "shadcn:shadcn/ui:https://ui.shadcn.com"; do
  IFS=: read -r file title source <<< "$name"
  show "$title" "$source" "ingest/web/$file.LICENSE"
done

# Each module, its folder, and the folders of the packages that are used.
list=$(for arch in arm64 amd64; do
  GOARCH=$arch go list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}}|{{.Version}}|{{.Dir}}|{{$.Dir}}{{end}}{{end}}' ./cmd/pagedock
done | sed '/^$/d' | sort -u)

while IFS='|' read -r path version root; do
  files=()
  # Some packages carry a license of their own, next to the one of their module.
  while read -r file; do files+=("$file"); done < <(
    grep -F "$path|$version|" <<< "$list" | grep "^$path|" | cut -d'|' -f4 | while read -r dir; do
      while :; do
        echo "$dir"
        [ "$dir" = "$root" ] && break
        dir=$(dirname "$dir")
      done
    done | sort -u | while read -r dir; do
      find "$dir" -maxdepth 1 -type f | grep -iE "/($names)[^/]*$" | grep -v '\.go$' | sort || true
    done)
  if [ ${#files[@]} = 0 ] || [ -z "${files[0]}" ]; then
    echo "No license text found for $path $version" >&2
    exit 1
  fi
  show "$path $version" "https://pkg.go.dev/$path@$version" "${files[@]}"
done < <(cut -d'|' -f1-3 <<< "$list" | sort -u)
