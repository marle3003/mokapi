import { describe, expect, it } from 'vitest'
import { sectionVisibility } from './dashboard-sections'
import type { AppInfo } from '@/types/dashboard'

function appInfo(searchEnabled: boolean): AppInfo {
  return { version: '1.0', activeServices: [], search: { enabled: searchEnabled }, playground: { enabled: false } }
}

describe('section visibility', () => {
  it('shows Faker only in the live dashboard', () => {
    expect(sectionVisibility(appInfo(false), 'live').faker).toBe(true)
    expect(sectionVisibility(appInfo(false), 'demo').faker).toBe(false)
  })

  it('shows Playground in the live and the demo dashboard', () => {
    expect(sectionVisibility(appInfo(false), 'live').playground).toBe(true)
    expect(sectionVisibility(appInfo(false), 'demo').playground).toBe(true)
  })

  it('shows Search only when enabled and not in the demo dashboard', () => {
    expect(sectionVisibility(appInfo(true), 'live').search).toBe(true)
    expect(sectionVisibility(appInfo(false), 'live').search).toBe(false)
    expect(sectionVisibility(appInfo(true), 'demo').search).toBe(false)
  })
})
