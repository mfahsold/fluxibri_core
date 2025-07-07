dofile(os.getenv("HOME") .. '/.config/conky/settings.lua')

if NET_IF == 'auto' or NET_IF == '' then
  local f = io.popen("ip route | awk '/default/ {print $5; exit}'")
  local intf = f:read('*l')
  f:close()
  if intf ~= nil and intf ~= '' then
    NET_IF = intf
  else
    NET_IF = 'eth0'
  end
end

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

function conky_get_battery()
  local f = io.popen('acpi -b 2>/dev/null')
  local out = f:read('*l') or ''
  f:close()
  local perc = out:match('(\d?\d?\d)%%')
  local stat = out:match(': (%a+),')
  if perc then
    return string.format('${color %s}BAT: %s%% %s${color}', COLORS.label, perc, stat or '')
  else
    return ''
  end
end

local function write_metrics(cpu, mem, swap, up, down, temp, batt)
  local file = io.open('/tmp/fluxi_metrics.json', 'w')
  if not file then return end
  local json = string.format('{"cpu":%s,"mem":%s,"swap":%s,"net_up":%s,"net_down":%s,"temp":"%s","battery":"%s"}',
                             cpu, mem, swap, up, down, temp, batt)
  file:write(json)
  file:close()
end

function conky_write_metrics()
  local cpu = tonumber(conky_parse('${cpu}')) or 0
  local mem = tonumber(conky_parse('${memperc}')) or 0
  local swap = tonumber(conky_parse('${swapperc}')) or 0
  local up = tonumber(conky_parse('${upspeedf ' .. NET_IF .. '}')) or 0
  local down = tonumber(conky_parse('${downspeedf ' .. NET_IF .. '}')) or 0
  local f = io.popen("sensors | awk '/^Package id 0:/ {print $4}'")
  local temp = (f:read('*l') or ''):match('([%d%.]+)') or ''
  f:close()
  f = io.popen('acpi -b 2>/dev/null')
  local batt_out = f:read('*l') or ''
  f:close()
  local batt = batt_out:match('(\d?\d?\d)%%') or ''
  write_metrics(cpu, mem, swap, up, down, temp, batt)
  return ''
end

