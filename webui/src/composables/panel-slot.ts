import type { InjectionKey } from 'vue'

// The place at the right edge of the dashboard view where the detail panel of a log is shown. The layout
// provides the selector of that place, a log that finds none (a component mounted alone) keeps its
// panel in place.
export const panelSlotId = 'dashboard-panel-slot'
export const panelSlotKey: InjectionKey<string> = Symbol('panelSlot')
