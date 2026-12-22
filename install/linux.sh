#!/usr/bin/env bash
set -euo pipefail

repo='tnkqq/vii'
asset='vii-linux-amd64.tar.gz'
default_release_base="https://github.com/${repo}/releases/latest/download"
release_base="${VII_RELEASE_BASE_URL:-$default_release_base}"
install_dir="${VII_INSTALL_DIR:-$HOME/.local/bin}"
work_dir="$(mktemp -d)"
staged=''

cleanup() {
  if [[ -n "$staged" ]]; then
    rm -f -- "$staged"
  fi
  rm -rf -- "$work_dir"
}
trap cleanup EXIT

download() {
  local name="$1"
  if [[ -d "$release_base" ]]; then
    cp -- "$release_base/$name" "$work_dir/$name"
  elif ! curl -fsSL "${release_base%/}/$name" -o "$work_dir/$name"; then
    if [[ "$release_base" == "$default_release_base" ]] && command -v gh >/dev/null 2>&1; then
      rm -f -- "$work_dir/$name"
      if ! gh release download --repo "$repo" --pattern "$name" --dir "$work_dir"; then
        echo "Не удалось скачать $name. Опубликуйте тег v* и дождитесь workflow Release: https://github.com/$repo/actions" >&2
        return 1
      fi
    else
      if [[ "$release_base" == "$default_release_base" ]]; then
        echo "Не удалось скачать $name. Опубликуйте тег v* и дождитесь workflow Release: https://github.com/$repo/actions" >&2
      else
        echo "Не удалось скачать $name из $release_base" >&2
      fi
      return 1
    fi
  fi
}

download "$asset"
download SHA256SUMS

expected="$(awk -v name="$asset" '$2 == name { print $1 }' "$work_dir/SHA256SUMS")"
if [[ ! "$expected" =~ ^[0-9a-fA-F]{64}$ ]]; then
  echo "В SHA256SUMS нет корректной суммы для $asset" >&2
  exit 1
fi
actual="$(sha256sum "$work_dir/$asset")"
actual="${actual%% *}"
if [[ "${actual,,}" != "${expected,,}" ]]; then
  echo "Контрольная сумма $asset не совпала" >&2
  exit 1
fi

tar -xzf "$work_dir/$asset" -C "$work_dir" vii
chmod 755 "$work_dir/vii"
"$work_dir/vii" --help >/dev/null

mkdir -p -- "$install_dir"
staged="$install_dir/.vii-install-$$"
install -m 755 "$work_dir/vii" "$staged"
mv -f -- "$staged" "$install_dir/vii"
staged=''

echo "Установлен $install_dir/vii"
if [[ "$install_dir" == "$HOME/.local/bin" && ":$PATH:" != *":$install_dir:"* ]]; then
  case "${SHELL##*/}" in
    zsh) profile="$HOME/.zshrc" ;;
    bash) profile="$HOME/.bashrc" ;;
    *) profile="$HOME/.profile" ;;
  esac
  path_line='export PATH="$HOME/.local/bin:$PATH"'
  if ! grep -qxF "$path_line" "$profile" 2>/dev/null; then
    printf '\n%s\n' "$path_line" >> "$profile"
  fi
  echo "PATH обновлён в $profile. Откройте новый терминал или выполните: source $profile"
elif [[ ":$PATH:" != *":$install_dir:"* ]]; then
  echo "Добавьте $install_dir в PATH для запуска vii из любого каталога."
fi
