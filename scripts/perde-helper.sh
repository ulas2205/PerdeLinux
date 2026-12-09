#!/bin/bash
#!/bin/sh
# Perde - VPN / gizlilik uygulamasi
# Copyright (c) 2026 Ulas Cavusoglu. Tum haklari saklidir.
#
# Lisans: GNU GPL-3.0 (bkz. LICENSE) veya ticari lisans (COMMERCIAL-LICENSE.md).
# Kapali kaynakli ticari kullanim, lisanssiz marka/dergi kullanimi veya bu
# kodun ucuncu taraf model egitimi icin veri seti olarak kullanilmasi
# telif hakki ihlalidir; hak sahibi yasal haklarini kullanir.

# Perde yetkili yardimcisi (root olarak calisir, sudoers ile tek komut olarak yetkilidir).
# Kullanim:
#   perde-helper run <mutlak-binary> [args...]   (izinli binary'ler ve arguman kisitlari asagida)
#   perde-helper migrate <pid> <cgroup-yolu>     sureci cgroup'a tasir
set -eu

deny() { echo "izinli olmayan istek: $*" >&2; exit 2; }

case "${1:-}" in
run)
  shift
  bin="${1:-}"
  case "$bin" in
    /usr/bin/nft|/usr/sbin/nft|/sbin/nft)
      case "${2:-}" in
        --check)
          [ "${3:-}" = "-f" ] || deny "nft $*"
          case "${4:-}" in */perde/generated/*.nft) ;; *) deny "nft $*";; esac
          ;;
        -f)
          case "${3:-}" in */perde/generated/*.nft) ;; *) deny "nft $*";; esac
          ;;
        delete)
          [ "${3:-}" = "table" ] || deny "nft $*"
          case "${4:-} ${5:-}" in "inet perde"|"inet perde_dns"|"ip6 perde6") ;; *) deny "nft $*";; esac
          [ "$#" -eq 5 ] || deny "nft $*"
          ;;
        list)
          case "${3:-}" in
            ruleset|tables) ;;
            table)
              case "${4:-} ${5:-}" in "inet perde"|"inet perde_dns"|"ip6 perde6") ;; *) deny "nft $*";; esac
              ;;
            *) deny "nft $*";;
          esac
          ;;
        *) deny "nft $*";;
      esac
      exec "$@"
      ;;
    /usr/bin/ip)
      case "${2:-}" in link|route|address|rule) ;; *) deny "ip $*";; esac
      case "${3:-}" in add|delete|del|replace|set|show|flush) ;; *) deny "ip $*";; esac
      exec "$@"
      ;;
    /usr/bin/cp)
      src=""; dest=""
      for a in "$@"; do
        case "$a" in -*) ;; *) src="$dest"; dest="$a";; esac
      done
      case "$src" in /*) ;; *) src="$(pwd)/$src";; esac
      case "$dest" in
        /usr/local/lib/perde/bin/perde|/usr/local/lib/perde/bin/perde.new|/usr/local/lib/perde/perde_gui.py|/usr/local/lib/perde/perde_gui.py.new|/usr/local/lib/perde/COMMIT|/usr/local/lib/perde/third_party/SHA256SUMS|/usr/local/lib/perde/third_party/lists/*|/etc/resolv.conf|/etc/resolv.conf.perde-bak) ;;
        *) deny "cp dest: $dest";;
      esac
      case "$src" in
        /home/*|/tmp/*|/usr/local/lib/perde/*|/etc/resolv.conf) ;;
        *) deny "cp src: $src";;
      esac
      exec "$@"
      ;;
    /usr/bin/mv)
      src=""; dest=""
      for a in "$@"; do
        case "$a" in -*) ;; *) src="$dest"; dest="$a";; esac
      done
      case "$dest" in
        /usr/local/lib/perde/bin/perde)
          case "$src" in */perde.new) ;; *) deny "mv $src -> $dest";; esac
          ;;
        /usr/local/lib/perde/perde_gui.py)
          case "$src" in */perde_gui.py.new) ;; *) deny "mv $src -> $dest";; esac
          ;;
        /etc/resolv.conf)
          [ "$src" = "/etc/resolv.conf.perde-bak" ] || deny "mv $src -> $dest"
          ;;
        *) deny "mv $src -> $dest";;
      esac
      exec "$@"
      ;;
    /usr/bin/resolvectl|/usr/local/lib/perde/third_party/bin/wg)
      exec "$@"
      ;;
    *)
      echo "izinli olmayan binary: $bin" >&2
      exit 2
      ;;
  esac
  ;;
migrate)
  pid="${2:-}"
  cg="${3:-}"
  case "$pid" in
    *[!0-9]*|"") echo "gecersiz pid" >&2; exit 2 ;;
  esac
  case "$cg" in
    /user.slice/*) ;;
    *) echo "gecersiz cgroup yolu" >&2; exit 2 ;;
  esac
  echo "$pid" >"/sys/fs/cgroup${cg}/cgroup.procs"
  ;;
*)
  echo "kullanim: perde-helper run <binary> ... | migrate <pid> <cgroup>" >&2
  exit 2
  ;;
esac
