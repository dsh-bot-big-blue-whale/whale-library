// Copyright (c) 2026 BGV
// SPDX-License-Identifier: LicenseRef-MITNC-1.1
// Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE

const ENVIRONMENT_KEYS = [
  'HOME', 'USER', 'LOGNAME', 'PATH', 'LANG', 'LANGUAGE', 'LC_ALL', 'LC_CTYPE',
  'DISPLAY', 'WAYLAND_DISPLAY', 'XDG_RUNTIME_DIR', 'XDG_DATA_DIRS',
  'XDG_CONFIG_DIRS', 'XDG_CURRENT_DESKTOP', 'DESKTOP_SESSION', 'XAUTHORITY',
  'DBUS_SESSION_BUS_ADDRESS', 'GDK_BACKEND', 'GTK_THEME', 'GTK_IM_MODULE',
  'QT_IM_MODULE', 'XMODIFIERS', 'SDL_IM_MODULE', 'NO_AT_BRIDGE',
  'LIBGL_ALWAYS_SOFTWARE', 'WEBKIT_DISABLE_COMPOSITING_MODE',
  'WEBKIT_DISABLE_DMABUF_RENDERER',
]

export function parseCommandLine(input) {
  if (input.length > 4096) throw new Error('命令行最多 4096 个字符。')
  const argv = []
  let value = ''
  let quote = null
  let escaped = false
  let started = false
  for (const character of input) {
    if (character === '\0') throw new Error('命令行不能包含 NUL。')
    if (escaped) {
      value += character
      escaped = false
      started = true
    } else if (character === '\\' && quote !== "'") {
      escaped = true
      started = true
    } else if (quote !== null) {
      if (character === quote) quote = null
      else value += character
      started = true
    } else if (character === '"' || character === "'") {
      quote = character
      started = true
    } else if (/\s/u.test(character)) {
      if (started) argv.push(value)
      value = ''
      started = false
    } else {
      value += character
      started = true
    }
    if (value.length > 4096 || argv.length > 64) throw new Error('命令行参数过多。')
  }
  if (escaped || quote !== null) throw new Error('引号或转义符没有闭合。')
  if (started) argv.push(value)
  if (argv.length === 0) argv.push('whale-library')
  if (argv.length > 64) throw new Error('命令行参数过多。')
  return argv
}

export function desktopEnvironment(source) {
  const environment = {}
  for (const key of ENVIRONMENT_KEYS) {
    if (typeof source[key] === 'string') environment[key] = source[key]
  }
  return environment
}

export function conciseError(value) {
  const text = String(value ?? '').trim().replaceAll('\0', '')
  return text.length <= 2000 ? text : `${text.slice(0, 2000)}…`
}
