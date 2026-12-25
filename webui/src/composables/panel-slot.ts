import type { InjectionKey } from 'vue'

// The place at the right edge of the dashboard view where the detail panel of a log is shown. The layout
// provides the selector of that place, a log that finds none (a component mounted alone) keeps its
// panel in place.
export const panelSlotId = 'dashboard-panel-slot'
export const panelSlotKey: InjectionKey<string> = Symbol('panelSlot')

// The same for the right side of a service: a log inside an entry (the requests of a path, the calls of
// a webhook) shows its panel there, over the entry, and not at the edge of the view.
export const detailPanelSlotId = 'detail-panel-slot'
