// Copyright (c) 2026 BGV
// SPDX-License-Identifier: LicenseRef-MITNC-1.1
// Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE

import { dirname } from 'node:path'
import { conciseError, desktopEnvironment, parseCommandLine } from './lib/launch.mjs'

export const name = 'whale-library'
export const inject = ['commands', 'subprocess']

export function apply(ctx) {
  let active = null
  let disposed = false
  const handles = new Set()

  function terminate(handle) {
    try {
      Promise.resolve(handle.terminate()).catch(() => {})
    } catch { /* The process may already have exited. */ }
  }

  ctx.effect(() => () => {
    disposed = true
    active = null
    for (const handle of handles) terminate(handle)
    handles.clear()
  }, 'whale-library: terminate launched library processes')

  async function launch(invocation) {
    if (disposed) return { kind: 'error', text: '插件已停用，不能启动馆藏书架。' }
    if (active !== null) {
      return { kind: 'success', text: '馆藏书架正在运行或启动中，没有重复启动。' }
    }
    active = { state: 'starting' }
    let timer
    try {
      const argv = parseCommandLine(invocation.rawInput.trim())
      const executable = await ctx.subprocess.resolveExecutable(
        argv[0], undefined, invocation.signal,
      )
      if (disposed) return { kind: 'error', text: '插件已停用，启动已取消。' }
      const handle = ctx.subprocess.spawn({
        argv: [executable, ...argv.slice(1)],
        cwd: dirname(executable),
        env: desktopEnvironment(process.env),
        stdio: {
          stdin: 'ignore',
          stdout: 'ignore',
          stderr: { maxBytes: 32768 },
        },
        graceMs: 5000,
      })
      if (disposed) {
        terminate(handle)
        active = null
        return { kind: 'error', text: '插件已停用，启动已取消。' }
      }
      handles.add(handle)
      active = { state: 'running', handle }
      handle.done.then(
        () => { handles.delete(handle); if (active?.handle === handle) active = null },
        () => { handles.delete(handle); if (active?.handle === handle) active = null },
      )
      const immediate = await Promise.race([
        handle.done.then(outcome => ({ outcome }), error => ({ error })),
        new Promise(resolve => {
          timer = setTimeout(() => resolve(null), 350)
        }),
      ])
      if (immediate?.error) {
        return { kind: 'error', text: `启动失败：${conciseError(immediate.error)}` }
      }
      if (immediate?.outcome && immediate.outcome.exitCode !== 0) {
        const detail = handle.collected.stderr?.readFrom(0).text
        return {
          kind: 'error',
          text: `程序立即退出（${immediate.outcome.exitCode ?? immediate.outcome.signal}）。${conciseError(detail)}`,
        }
      }
      return {
        kind: 'success',
        text: `已启动馆藏书架：${argv[0]}${immediate?.outcome ? '（程序已正常退出）' : ''}`,
      }
    } catch (error) {
      active = null
      return { kind: 'error', text: `无法启动馆藏书架：${conciseError(error)}` }
    } finally {
      if (timer !== undefined) clearTimeout(timer)
    }
  }

  ctx.commands.register({
    name: 'library',
    description: '启动馆藏书架 / Launch Whale Library',
    input: { hint: '[executable] [args…]；默认 whale-library' },
    handler: launch,
  })
}
