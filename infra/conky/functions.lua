dofile(os.getenv("HOME") .. '/.config/conky/settings.lua')

function conky_get_temp()
  local f = io.popen("sensors | awk '/^Package id 0:/ {print $4}'")
  local t = f:read('*l') or ''
  f:close()
  return string.format('${color %s}Temp: %s${color}', COLORS.value, t)
end

function conky_get_nfs_io()
  local f = io.popen('nfsiostat 1 2 ' .. MOUNT_POINT)
  local out = f:read('*a')
  f:close()
  local r = out:match('read:%s+[%d%.]+%s+([%d%.]+)')
  local w = out:match('write:%s+[%d%.]+%s+([%d%.]+)')
  return string.format('${color %s}NFS R/W: %s/%s MB/s${color}',
                       COLORS.label, r or '0', w or '0')
end

function conky_get_nfs_status()
  local f = io.popen('ping -qc1 -W1 ' .. SERVER_IP)
  local res = f:read('*a')
  f:close()
  local ok = res:find('1 received') ~= nil
  if ok then
    return '${color ' .. COLORS.value .. '}OK${color}'
  else
    return '${color ' .. COLORS.warn .. '}FAIL${color}'
  end
end

function conky_get_disk_usage()
  return string.format('${color %s}Disk: ${fs_used_perc %s}%% ${fs_bar 6,120 %s}${color}',
                       COLORS.label, DISK_PATH, DISK_PATH)
end

function conky_get_net_speed()
  return string.format('${color %s}Net: ${upspeedf %s}/${downspeedf %s} kB/s${color}',
                       COLORS.label, NET_IF, NET_IF)
end

