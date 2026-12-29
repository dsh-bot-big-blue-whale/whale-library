// Copyright (c) 2026 BGV
// SPDX-License-Identifier: LicenseRef-MITNC-1.1
// Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE

import assert from 'node:assert/strict'
import test from 'node:test'
import { readFileSync } from 'node:fs'
import { desktopEnvironment, parseCommandLine } from './launch.mjs'
import { apply } from '../index.mjs'

test('package is a complete DSH bundle', () => {
  const manifest = JSON.parse(readFileSync(new URL('../package.json', import.meta.url), 'utf8'))
  assert.equal(manifest.main, 'index.mjs')
  assert.equal(manifest.license, 'SEE LICENSE IN LICENSE')
  const license = readFileSync(new URL('../LICENSE', import.meta.url), 'utf8')
  assert.match(license, /MIT \+ No Capture License \(MITNC-1\.1\)/)
  assert.match(license, /Copyright \(c\) 2026 BGV/)
  assert.equal(manifest.dsh.bundle.patch, './cordis.patch.yml')
  assert.ok(manifest.files.includes('cordis.patch.yml'))
  const patch = readFileSync(new URL('../cordis.patch.yml', import.meta.url), 'utf8')
  assert.match(patch, /name:\s*'dsh-whale-library'/)
})

test('default and quoted argv do not use a shell', () => {
  assert.deepEqual(parseCommandLine(''), ['whale-library'])
  assert.deepEqual(
    parseCommandLine('"/opt/Whale Library.AppImage" --appimage-extract-and-run'),
    ['/opt/Whale Library.AppImage', '--appimage-extract-and-run'],
  )
  assert.deepEqual(parseCommandLine('whale-library; touch /tmp/nope'), ['whale-library;', 'touch', '/tmp/nope'])
  assert.throws(() => parseCommandLine('"unterminated'), /没有闭合/)
  assert.throws(() => parseCommandLine('bad\0value'), /NUL/)
})

test('desktop environment excludes credentials and host injections', () => {
  const environment = desktopEnvironment({
    HOME: '/nonexistent/whale-home', DISPLAY: ':0', LANG: 'zh_CN.UTF-8',
    GITHUB_TOKEN: 'secret', LD_PRELOAD: '/tmp/inject.so', CUSTOM_SECRET: 'secret',
  })
  assert.deepEqual(environment, {
    HOME: '/nonexistent/whale-home', LANG: 'zh_CN.UTF-8', DISPLAY: ':0',
  })
})

function deferred() {
  let resolve
  let reject
  const promise = new Promise((yes, no) => { resolve = yes; reject = no })
  return { promise, resolve, reject }
}

function fixture(overrides = {}) {
  const definition = {}
  const process = deferred()
  const handle = {
    done: process.promise,
    terminate: () => { calls.push({ type: 'terminate' }); return Promise.resolve() },
    collected: { stderr: { readFrom: () => ({ text: 'mock failure' }) } },
  }
  const calls = []
  let dispose = () => { throw new Error('effect cleanup was not registered') }
  const ctx = {
    effect: callback => { dispose = callback() },
    commands: { register: value => { definition.value = value } },
    subprocess: {
      resolveExecutable: overrides.resolveExecutable || (async (program, _env, _signal) => {
        calls.push({ type: 'resolve', program })
        return program.startsWith('/') ? program : `/usr/bin/${program}`
      }),
      spawn: spec => { calls.push({ type: 'spawn', spec }); overrides.onSpawn?.(); return handle },
    },
  }
  apply(ctx)
  return { definition: definition.value, calls, process, handle, dispose: () => dispose(), ...overrides }
}

test('command launches absolute AppImage with bounded environment', async () => {
  const { definition, calls, process } = fixture()
  const result = await definition.handler({
    rawInput: '"/opt/Whale Library.AppImage" --appimage-extract-and-run',
    signal: new AbortController().signal,
  })
  assert.equal(result.kind, 'success')
  const spawn = calls.find(call => call.type === 'spawn').spec
  assert.deepEqual(spawn.argv, ['/opt/Whale Library.AppImage', '--appimage-extract-and-run'])
  assert.equal(spawn.cwd, '/opt')
  assert.equal(spawn.signal, undefined)
  process.resolve({ exitCode: 0, signal: null })
})

test('duplicate launch is rejected while first process is alive', async () => {
  const { definition, process } = fixture()
  const invocation = { rawInput: '', signal: new AbortController().signal }
  assert.equal((await definition.handler(invocation)).kind, 'success')
  const second = await definition.handler(invocation)
  assert.match(second.text, /没有重复启动/)
  process.resolve({ exitCode: 0, signal: null })
})

test('immediate native failure returns stderr and allows retry', async () => {
  const { definition, process } = fixture()
  process.resolve({ exitCode: 2, signal: null })
  const result = await definition.handler({ rawInput: '', signal: new AbortController().signal })
  assert.equal(result.kind, 'error')
  assert.match(result.text, /mock failure/)
  process.resolve({ exitCode: 0, signal: null })
})

test('disabling the plugin terminates a running child', async () => {
  const { definition, calls, process, dispose } = fixture()
  assert.equal((await definition.handler({ rawInput: '', signal: new AbortController().signal })).kind, 'success')
  dispose()
  assert.equal(calls.filter(call => call.type === 'terminate').length, 1)
  assert.match((await definition.handler({ rawInput: '', signal: new AbortController().signal })).text, /已停用/)
  process.resolve({ exitCode: 0, signal: null })
})

test('disabling during executable resolution prevents a late spawn', async () => {
  const resolving = deferred()
  const { definition, calls, dispose } = fixture({ resolveExecutable: () => resolving.promise })
  const launching = definition.handler({ rawInput: '', signal: new AbortController().signal })
  await Promise.resolve()
  dispose()
  resolving.resolve('/opt/Whale Library.AppImage')
  assert.match((await launching).text, /启动已取消/)
  assert.equal(calls.some(call => call.type === 'spawn'), false)
})

test('a child spawned during disposal is terminated immediately', async () => {
  let dispose
  const fixtureState = fixture({ onSpawn: () => dispose() })
  dispose = fixtureState.dispose
  const result = await fixtureState.definition.handler({ rawInput: '', signal: new AbortController().signal })
  assert.match(result.text, /启动已取消/)
  assert.equal(fixtureState.calls.filter(call => call.type === 'terminate').length, 1)
  fixtureState.process.resolve({ exitCode: 0, signal: null })
})
