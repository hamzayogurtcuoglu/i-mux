#!/bin/sh
# Publishes the phone's app (internal/phone/web) to the gh-pages branch, which
# GitHub Pages serves (D136): app/<tag>/ is kept for good, since computers of
# that version open it; app/latest/ and app/sw.js are the newest release's.
# release.yml runs it on a tag; GITHUB_TOKEN (or your own login) pushes:
#   scripts/publish-phone-app.sh v0.85.0
set -eu

tag=${1:?usage: publish-phone-app.sh vX.Y.Z}
case $tag in
v[0-9]*.[0-9]*.[0-9]*) ;;
*)
	echo "publish-phone-app: $tag is not a release tag" >&2
	exit 1
	;;
esac
case $tag in
*-*)
	echo "publish-phone-app: $tag is not a release tag" >&2
	exit 1
	;;
esac

root=$(git rev-parse --show-toplevel)
src=$root/internal/phone/web
dir=$(mktemp -d)
cleanup() { git -C "$root" worktree remove --force "$dir" 2>/dev/null || rm -rf "$dir"; }
trap cleanup EXIT

if ! git -C "$root" fetch -q --depth=1 origin gh-pages; then
	echo "publish-phone-app: the repository has no gh-pages branch" >&2
	exit 1
fi
git -C "$root" worktree add -q --detach "$dir" FETCH_HEAD

mkdir -p "$dir/app"
rm -rf "${dir:?}/app/$tag"
cp -R "$src" "$dir/app/$tag"
newest=$tag
for d in "$dir"/app/v[0-9]*; do
	newest=$(printf '%s\n%s\n' "$newest" "${d##*/}" | sort -V | tail -n 1)
done
if [ "$newest" = "$tag" ]; then
	rm -rf "${dir:?}/app/latest"
	cp -R "$src" "$dir/app/latest"
	cp "$src/sw.js" "$dir/app/sw.js"
fi
touch "$dir/.nojekyll"

git -C "$dir" add -A
if git -C "$dir" diff --cached --quiet; then
	echo "publish-phone-app: app/$tag is already published"
	exit 0
fi
git -C "$dir" commit -q -m "Phone app $tag"
git -C "$dir" push -q origin HEAD:gh-pages
echo "publish-phone-app: app/$tag published"
