#!/usr/bin/env bash
set -euo pipefail

IFS=$'\n\t'
export LC_ALL=C

readonly EXPECTED_SWAPPINESS=10
readonly EXPECTED_ZRAM_SIZE_MIB=4096
readonly EXPECTED_ZRAM_COMPRESSION=lz4
readonly EXPECTED_ZRAM_PRIORITY=100

readonly SYSCTL_DROPIN=/etc/sysctl.d/99-z-fluxibri.conf
readonly MODULES_LOAD=/etc/modules-load.d/zram.conf
readonly MODPROBE_CONF=/etc/modprobe.d/zram.conf
readonly UDEV_RULES=/etc/udev/rules.d/99-zram-fluxibri.rules
readonly ZRAM_SWAP_UNIT=/etc/systemd/system/dev-zram0.swap

usage() {
    printf 'Usage: %s [--apply]\n' "${0##*/}" >&2
    printf '\n' >&2
    printf '  (no flag)  Report the host memory-tuning state. Read-only.\n' >&2
    printf '  --apply    Configure persistent zram swap and swappiness. Privileged.\n' >&2
}

die() {
    printf 'FAIL: %s\n' "$*" >&2
    exit 1
}

read_swappiness() {
    [[ -r /proc/sys/vm/swappiness ]] || {
        printf 'unknown\n'
        return 0
    }
    cat /proc/sys/vm/swappiness
}

read_zram_device() {
    local device
    for device in /dev/zram*; do
        [[ -b $device ]] || continue
        printf '%s\n' "$device"
        return 0
    done
    printf 'absent\n'
}

read_zram_size_mib() {
    local device=$1
    [[ -b $device ]] || {
        printf 'n/a\n'
        return 0
    }
    zramctl --noheadings --output DISKSIZE --bytes "$device" 2>/dev/null |
        awk '{printf "%d\n", $1 / 1048576}'
}

read_zram_compression() {
    local device=$1
    [[ -b $device ]] || {
        printf 'n/a\n'
        return 0
    }
    zramctl --noheadings --output ALGORITHM "$device" 2>/dev/null | awk '{print $1}'
}

read_swap_backends() {
    swapon --show=NAME,TYPE,SIZE,PRIO --noheadings 2>/dev/null | awk '{printf "%s(%s,%s,prio %s) ", $1, $2, $3, $4}'
    printf '\n'
}

module_loaded() {
    [[ -r /proc/modules ]] || return 1
    awk '$1 == "zram" {found = 1} END {exit !found}' /proc/modules
}

report_row() {
    printf '%-18s %-34s %s\n' "$1" "$2" "$3"
}

report() {
    local swappiness zram_device zram_size zram_compression backends verdict

    swappiness=$(read_swappiness)
    zram_device=$(read_zram_device)
    zram_size=$(read_zram_size_mib "$zram_device")
    zram_compression=$(read_zram_compression "$zram_device")
    backends=$(read_swap_backends)

    printf 'host memory tuning (expected: zram %s MiB %s prio %s, swappiness %s)\n' \
        "$EXPECTED_ZRAM_SIZE_MIB" "$EXPECTED_ZRAM_COMPRESSION" \
        "$EXPECTED_ZRAM_PRIORITY" "$EXPECTED_SWAPPINESS"
    printf '\n'

    [[ $swappiness == "$EXPECTED_SWAPPINESS" ]] && verdict=ok || verdict=DRIFT
    report_row swappiness "$swappiness" "$verdict (expected $EXPECTED_SWAPPINESS)"

    if module_loaded; then
        report_row zram-module loaded ok
    else
        report_row zram-module absent 'DRIFT (not loaded)'
    fi

    [[ $zram_device == absent ]] && verdict=DRIFT || verdict=ok
    report_row zram-device "$zram_device" "$verdict"

    [[ $zram_size == "$EXPECTED_ZRAM_SIZE_MIB" ]] && verdict=ok || verdict=DRIFT
    report_row zram-size "${zram_size} MiB" "$verdict (expected $EXPECTED_ZRAM_SIZE_MIB)"

    [[ $zram_compression == "$EXPECTED_ZRAM_COMPRESSION" ]] && verdict=ok || verdict=DRIFT
    report_row zram-compression "$zram_compression" "$verdict (expected $EXPECTED_ZRAM_COMPRESSION)"

    report_row swap-backends "$backends" 'informational'

    printf '\n'
    report_row sysctl-dropin \
        "$([[ -e $SYSCTL_DROPIN ]] && echo present || echo absent)" \
        "$SYSCTL_DROPIN"
    report_row modules-load \
        "$([[ -e $MODULES_LOAD ]] && echo present || echo absent)" \
        "$MODULES_LOAD"
    report_row udev-rules \
        "$([[ -e $UDEV_RULES ]] && echo present || echo absent)" \
        "$UDEV_RULES"
    report_row zram-swap-unit \
        "$([[ -e $ZRAM_SWAP_UNIT ]] && echo present || echo absent)" \
        "$ZRAM_SWAP_UNIT"
}

write_managed_file() {
    local path=$1 content=$2 mode=$3 tmp

    /usr/bin/mkdir -p "$(/usr/bin/dirname "$path")" || \
        die "cannot create the parent directory of $path"

    tmp=$(mktemp) || die "cannot create a temporary file for $path"
    printf '%s' "$content" > "$tmp" || die "cannot stage $path"
    chmod "$mode" "$tmp" || die "cannot set mode on the staged $path"

    if [[ -e $path ]] && cmp -s "$tmp" "$path"; then
        rm -f -- "$tmp"
        printf 'unchanged\t%s\n' "$path"
        return 0
    fi

    if [[ -e $path ]]; then
        cp -- "$path" "${path}.fluxibri-backup" || die "cannot back up $path"
    fi
    mv -- "$tmp" "$path" || die "cannot publish $path"
    chmod "$mode" "$path" || die "cannot set mode on $path"
    printf 'published\t%s\n' "$path"
}

apply() {
    local content

    [[ $(id -u) -eq 0 ]] || command -v sudo >/dev/null 2>&1 || \
        die 'applying host tuning needs root or sudo'

    write_managed_file "$SYSCTL_DROPIN" "vm.swappiness=$EXPECTED_SWAPPINESS"$'\n' 0644
    write_managed_file "$MODULES_LOAD" 'zram'$'\n' 0644
    write_managed_file "$MODPROBE_CONF" 'options zram num_devices=1'$'\n' 0644

    content=$(printf 'KERNEL=="zram0", ATTR{comp_algorithm}="%s", ATTR{disksize}="%sM", PROGRAM="/sbin/mkswap /dev/zram0", TAG+="systemd", ENV{SYSTEMD_WANTS}="dev-zram0.swap"' \
        "$EXPECTED_ZRAM_COMPRESSION" "$EXPECTED_ZRAM_SIZE_MIB")
    content+=$'\n'
    write_managed_file "$UDEV_RULES" "$content" 0644

    content='[Unit]
Description=Fluxibri compressed RAM swap (zram0)
DefaultDependencies=no

[Swap]
What=/dev/zram0
Priority='$EXPECTED_ZRAM_PRIORITY'
Options=discard

[Install]
WantedBy=swap.target
'
    write_managed_file "$ZRAM_SWAP_UNIT" "$content" 0644

    printf '\n'
    printf 'persistent configuration written.\n'
    printf 'Activate without rebooting:\n'
    printf '  sudo modprobe zram num_devices=1\n'
    printf '  sudo udevadm control --reload-rules && sudo udevadm trigger --subsystem-match=block\n'
    printf '  sudo systemctl daemon-reload\n'
    printf '  sudo systemctl enable dev-zram0.swap\n'
    printf '  sudo systemctl start dev-zram0.swap\n'
    printf '  sudo sysctl --system\n'
}

case $# in
    0)
        report
        ;;
    1)
        [[ $1 == --apply ]] || { usage; exit 2; }
        apply
        ;;
    *)
        usage
        exit 2
        ;;
esac
