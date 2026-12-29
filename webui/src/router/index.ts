import { isOnlySelectionChange } from '@/composables/log-selection'
import { getRouteName } from '@/composables/dashboard'
import { httpOperationRoute, httpPathRoute } from '@/composables/breadcrumb'
import { siteBasePath } from '@/composables/site-base'
import { systemLabel, systemSidesOf } from '@/composables/system-sides'
import { removeHeadTag, setHeadTag } from '@/composables/meta'
import { findCompareTool } from '@/composables/compare-tools'
import { createRouter, createWebHistory, createMemoryHistory, useRoute as baseRoute, type RouteLocationRaw, type RouteRecordRaw, type MatcherLocation, type RouteLocationNormalized } from 'vue-router'

const base = siteBasePath()

export function useRoute() {
  const route = baseRoute()
  const context = {
    service: route.params.service?.toString(),
    path: route.params.path?.toString(),
    operation: route.params.operation?.toString()
  }

  function service(service: Service | string, type: string): RouteLocationRaw{
    let name;
    if (typeof service === 'string') {
      name = service
    } else {
      name = service.name
    }
    return {
        name: getRouteName(`${type}Service`).value,
        params: { service: name },
    }
  }

  function httpPath(service: Service, path: HttpPath): RouteLocationRaw {
    return httpPathRoute(service.name, path.path)
  }

  function httpOperation(service: Service, path: HttpPath, operation: HttpOperationInfo): RouteLocationRaw {
    return httpOperationRoute(service.name, path.path, operation.method)
  }

  return {service, httpPath, httpOperation, context, router, ...route}
}

const dashboardView = () => import('@/views/DashboardView.vue')

function createDashboardRoute(mode: 'live' | 'demo'): RouteRecordRaw {
  const getRouteName = (name: string) => mode === 'live' ? name : name + '-demo';

  return {
    path: mode === 'live' ? '/dashboard' : '/dashboard-demo',
    name: getRouteName('dashboard'),
    meta: {
        mode: mode,
        title: 'Dashboard'
    },
    component: dashboardView,
    children: [
      {
        path: 'services',
        name: getRouteName('serviceList'),
        component: dashboardView
      },
      {
        path: 'search',
        name: getRouteName('search'),
        component: dashboardView,
        meta: { title: 'Dashboard - Search'}
      },
      {
        path: 'http',
        name: getRouteName('http'),
        component: dashboardView,
        meta: { title: 'Dashboard - HTTP' },
        children: [
          {
            path: 'services/:service',
            name: getRouteName('httpService'),
            component: dashboardView,
            meta: { service: 'http', title: ({ params }: MatcherLocation) => `Dashboard - HTTP – ${params.service}` }
          },
          {
            path: 'log/:service',
            name: getRouteName('httpServiceLog'),
            component: dashboardView,
            meta: { service: 'http', title: ({ params }: MatcherLocation) => `Dashboard - HTTP – ${params.service} requests` }
          },
          {
            path: 'log/:service/streams',
            name: getRouteName('httpServiceStreams'),
            component: dashboardView,
            meta: { service: 'http', title: ({ params }: MatcherLocation) => `Dashboard - HTTP – ${params.service} streams` }
          },
          {
            path: 'log',
            name: getRouteName('httpLog'),
            component: dashboardView,
            meta: { title: 'Dashboard - HTTP – Requests' }
          },
          {
            path: 'requests/:id',
            name: getRouteName('httpRequest'),
            component: dashboardView,
            meta: { 
              service: 'http',
              title: ({ params }: MatcherLocation) => `Dashboard - HTTP Request – ${params.id}`,
              noindex: true
            }
          },
          {
            path: 'services/:service/paths/:endpoint(.*)*',
            name: getRouteName('httpEndpoint'),
            component: dashboardView,
            meta: { service: 'http', title: ({ params }: MatcherLocation) => `Dashboard - HTTP Endpoint – ${params.service}/${params.endpoint}` }
          },
          {
            // without a method: the first one of the webhook, or a webhook that has no operations
            path: 'services/:service/webhooks/:webhook/:method?',
            name: getRouteName('httpWebhook'),
            component: dashboardView,
            meta: { service: 'http', title: ({ params }: MatcherLocation) => `Dashboard - HTTP Webhook – ${[`${params.service}/${params.webhook}`, params.method].filter(Boolean).join(' ')}` }
          },
          {
            // links from before paths moved below /paths (Storybook addon, docs, bookmarks, pins);
            // /paths/... and /webhooks/... are static segments and win over this catch-all
            path: 'services/:service/:endpoint(.*)*',
            name: getRouteName('httpEndpointLegacy'),
            redirect: to => ({ name: getRouteName('httpEndpoint'), params: to.params, query: to.query, hash: to.hash })
          }
        ]
      },
      {
        path: 'kafka',
        name: getRouteName('kafka'),
        component: dashboardView,
        meta: { title: 'Dashboard - Kafka' },
        children: [
          {
            path: 'service/:service',
            name: getRouteName('kafkaService'),
            component: dashboardView,
            meta: { service: 'kafka', title: ({ params }: MatcherLocation) => `Dashboard - Kafka – ${params.service}` }
          },
          {
            path: 'log/:service',
            name: getRouteName('kafkaServiceLog'),
            component: dashboardView,
            meta: { service: 'kafka', title: ({ params }: MatcherLocation) => `Dashboard - Kafka – ${params.service} messages` }
          },
          {
            path: 'log',
            name: getRouteName('kafkaLog'),
            component: dashboardView,
            meta: { title: 'Dashboard - Kafka – Messages' }
          },
          {
            path: 'service/:service/servers/:server',
            name: getRouteName('kafkaServer'),
            component: dashboardView,
            meta: { service: 'kafka', title: ({ params }: MatcherLocation) => `Dashboard - Kafka Server – ${params.server}` },
          },
          {
            path: 'service/:service/topics/:topic',
            name: getRouteName('kafkaTopic'),
            component: dashboardView,
            meta: {
              service: 'kafka',
              title: ({ params }: MatcherLocation) => `Dashboard - Kafka Topic – ${params.topic}`
            },
          },
          {
            path: 'service/:service/groups/:group',
            name: getRouteName('kafkaGroup'),
            component: dashboardView,
            meta: { service: 'kafka', title: ({ params }: MatcherLocation) => `Dashboard - Kafka Group – ${params.group}` }
          },
          {
            path: 'service/:service/groups/:group/:member',
            name: getRouteName('kafkaGroupMember'),
            component: dashboardView,
            meta: { service: 'kafka', title: ({ params }: MatcherLocation) => `Dashboard - Kafka Group Member – ${params.member}` }
          },
          {
            path: 'messages/:id',
            name: getRouteName('kafkaMessage'),
            component: dashboardView,
            meta: { 
              service: 'kafka',
              title: ({ params }: MatcherLocation) => `Dashboard - Kafka Message – ${params.id}`,
              noindex: true
            }
          },
          {
            path: 'service/:service/requests/:id',
            name: getRouteName('kafkaRequest'),
            component: dashboardView,
            meta: { 
              service: 'kafka',
              title: ({ params }: MatcherLocation) => `Dashboard - Kafka Request – ${params.id}`,
              noindex: true
            }
          },
          {
            path: 'service/:service/clients/:clientId',
            name: getRouteName('kafkaClient'),
            component: dashboardView,
            meta: { service: 'kafka', title: ({ params }: MatcherLocation) => `Dashboard - Kafka Client – ${params.clientId}` }
          }
        ]
      },
      {
        path: 'ldap',
        name: getRouteName('ldap'),
        component: dashboardView,
        meta: { title: 'Dashboard - LDAP' },
        children: [
          {
            path: 'service/:service',
            name: getRouteName('ldapService'),
            component: dashboardView,
            meta: { service: 'ldap', title: ({ params }: MatcherLocation) => `Dashboard - LDAP Service – ${params.service}` },
          },
          {
            path: 'log/:service',
            name: getRouteName('ldapServiceLog'),
            component: dashboardView,
            meta: { service: 'ldap', title: ({ params }: MatcherLocation) => `Dashboard - LDAP – ${params.service} requests` }
          },
          {
            path: 'log',
            name: getRouteName('ldapLog'),
            component: dashboardView,
            meta: { title: 'Dashboard - LDAP – Requests' }
          },
          {
            path: 'ldap/requests/:id',
            name: getRouteName('ldapRequest'),
            component: dashboardView,
            meta: { 
              service: 'ldap',
              title: ({ params }: MatcherLocation) => `Dashboard - LDAP Request – ${params.id}`,
              noindex: true
            }
          },
        ]
      },
      {
        path: 'mail',
        name: getRouteName('mail'),
        component: dashboardView,
        meta: { title: 'Dashboard - Mail' },
        children: [
          {
            path: 'service/:service',
            name: getRouteName('mailService'),
            component: dashboardView,
            meta: { service: 'mail', title: ({ params }: MatcherLocation) => `Dashboard - Mail Service – ${params.service}` },
          },
          {
            path: 'log/:service',
            name: getRouteName('mailServiceLog'),
            component: dashboardView,
            meta: { service: 'mail', title: ({ params }: MatcherLocation) => `Dashboard - Mail – ${params.service} mails` }
          },
          {
            path: 'log',
            name: getRouteName('mailLog'),
            component: dashboardView,
            meta: { title: 'Dashboard - Mail – Mails' }
          },
          {
            path: 'service/:service/maiboxes/:name',
            name: getRouteName('smtpMailbox'),
            component: dashboardView,
            meta: { service: 'mail', title: ({ params }: MatcherLocation) => `Dashboard - Mailbox – ${params.name}` }
          },
          {
            path: 'mail/mails/:id',
            name: getRouteName('smtpMail'),
            component: dashboardView,
            meta: { 
              service: 'mail',
              title: ({ params }: MatcherLocation) => `Dashboard - Mail – ${params.id}`,
              noindex: true
            }
          },
        ]
      },
      {
        path: 'mqtt',
        name: getRouteName('mqtt'),
        component: dashboardView,
        meta: { title: 'Dashboard - MQTT' },
        children: [
          {
            path: 'service/:service',
            name: getRouteName('mqttService'),
            component: dashboardView,
            meta: { service: 'mqtt', title: ({ params }: MatcherLocation) => `Dashboard - MQTT – ${params.service}` }
          },
          {
            path: 'log/:service',
            name: getRouteName('mqttServiceLog'),
            component: dashboardView,
            meta: { service: 'mqtt', title: ({ params }: MatcherLocation) => `Dashboard - MQTT – ${params.service} messages` }
          },
          {
            path: 'log',
            name: getRouteName('mqttLog'),
            component: dashboardView,
            meta: { title: 'Dashboard - MQTT – Messages' }
          },
          {
            path: 'service/:service/servers/:server',
            name: getRouteName('mqttServer'),
            component: dashboardView,
            meta: { service: 'mqtt', title: ({ params }: MatcherLocation) => `Dashboard - MQTT Server – ${params.server}` },
          },
          {
            path: 'service/:service/topics/:topic',
            name: getRouteName('mqttTopic'),
            component: dashboardView,
            meta: {
              service: 'mqtt',
              title: ({ params }: MatcherLocation) => `Dashboard - MQTT Topic – ${params.topic}`
            },
          },
          {
            path: 'messages/:id',
            name: getRouteName('mqttMessage'),
            component: dashboardView,
            meta: { 
              service: 'mqtt',
              title: ({ params }: MatcherLocation) => `Dashboard - MQTT Message – ${params.id}`,
              noindex: true
            }
          },
          {
            path: 'service/:service/requests/:id',
            name: getRouteName('mqttRequest'),
            component: dashboardView,
            meta: { 
              service: 'mqtt',
              title: ({ params }: MatcherLocation) => `Dashboard - MQTT Request – ${params.id}`,
              noindex: true
            }
          },
          {
            path: 'service/:service/clients/:clientId',
            name: getRouteName('mqttClient'),
            component: dashboardView,
            meta: { service: 'mqtt', title: ({ params }: MatcherLocation) => `Dashboard - MQTT Client – ${params.clientId}` }
          }
        ]
      },
      {
        path: 'websocket',
        name: getRouteName('websocket'),
        component: dashboardView,
        meta: { title: 'Dashboard - Websocket' },
        children: [
          {
            path: 'service/:service',
            name: getRouteName('websocketService'),
            component: dashboardView,
            meta: { service: 'websocket', title: ({ params }: MatcherLocation) => `Dashboard - Websocket – ${params.service}` }
          },
          {
            path: 'log/:service',
            name: getRouteName('websocketServiceLog'),
            component: dashboardView,
            meta: { service: 'websocket', title: ({ params }: MatcherLocation) => `Dashboard - Websocket – ${params.service} messages` }
          },
          {
            path: 'log',
            name: getRouteName('websocketLog'),
            component: dashboardView,
            meta: { title: 'Dashboard - Websocket – Messages' }
          },
          {
            path: 'service/:service/servers/:server',
            name: getRouteName('websocketServer'),
            component: dashboardView,
            meta: { service: 'websocket', title: ({ params }: MatcherLocation) => `Dashboard - Websocket Server – ${params.server}` },
          },
          {
            path: 'service/:service/channels/:channel',
            name: getRouteName('websocketChannel'),
            component: dashboardView,
            meta: {
              service: 'websocket',
              title: ({ params }: MatcherLocation) => `Dashboard - Websocket Channel – ${params.channel}`
            },
          },
          {
            path: 'messages/:id',
            name: getRouteName('websocketMessage'),
            component: dashboardView,
            meta: { 
              service: 'websocket',
              title: ({ params }: MatcherLocation) => `Dashboard - Websocket Message – ${params.id}`,
              noindex: true
            }
          },
          {
            path: 'service/:service/clients/:id',
            name: getRouteName('websocketClient'),
            component: dashboardView,
            meta: { service: 'websocket', title: ({ params }: MatcherLocation) => `Dashboard - Websocket Client – ${params.id}` }
          },
          {
            path: 'service/:service/events/:id',
            name: getRouteName('websocketEvent'),
            component: dashboardView,
            meta: { 
              service: 'websocket',
              title: ({ params }: MatcherLocation) => `Dashboard - Websocket Event – ${params.id}`,
              noindex: true
            }
          },
        ]
      },
      {
        path: 'jobs',
        name: getRouteName('jobs'),
        component: dashboardView,
        meta: { title: 'Dashboard - Jobs' },
        children: [
          {
            path: ':id',
            name: getRouteName('job'),
            component: dashboardView,
            meta: {
              title: ({ params }: MatcherLocation) => `Dashboard - Job – ${params.id}`,
              noindex: true
            }
          }
        ]
      },
      {
        path: 'timeline',
        name: getRouteName('timeline'),
        component: dashboardView,
        meta: { title: 'Dashboard - Timeline' }
      },
      {
        path: 'configs',
        name: getRouteName('configs'),
        component: dashboardView,
        meta: { title: 'Dashboard - Configs' }
      },
      {
        path: 'config/:id',
        name: getRouteName('config'),
        component: dashboardView,
        meta: { 
          title: ({ params }: MatcherLocation) => `Dashboard - Config – ${params.id}`,
          noindex: true
        }
      },
      {
        path: 'system',
        name: getRouteName('system'),
        component: dashboardView,
        meta: { title: 'Dashboard - System' }
      },
      {
        path: 'system/startup',
        name: getRouteName('systemStartup'),
        component: dashboardView,
        meta: { title: 'Dashboard - System: Startup' }
      },
      {
        // `default`, `logs`, ... or the type and the name of an API (see system-sides.ts), each as one segment
        path: 'system/stores/:store*',
        name: getRouteName('systemStores'),
        component: dashboardView,
        meta: {
          title: ({ params }: MatcherLocation) => `Dashboard - ${systemLabel(systemSidesOf({ name: 'systemStores', params })!)}`,
          noindex: true
        }
      },
      {
        path: 'faker',
        name: getRouteName('faker'),
        component: dashboardView,
        meta: { title: 'Dashboard - Faker' }
      },
      {
        path: 'playground',
        name: getRouteName('playground'),
        component: dashboardView,
        meta: { title: 'Dashboard - Playground' }
      },
      {
        path: 'playground/:name',
        name: getRouteName('playgroundScript'),
        component: dashboardView,
        meta: {
          title: ({ params }: MatcherLocation) => `Dashboard - Playground: ${params.name}`,
          noindex: true
        }
      },
      {
        // the former path of the Faker view, kept for pinned tabs and links
        path: 'tree',
        redirect: to => ({ name: getRouteName('faker'), query: to.query, hash: to.hash })
      },
    ]
  }
}

let startPageRoute: RouteRecordRaw
if (import.meta.env.VITE_WEBSITE == 'false') {
  startPageRoute = {
    path: '/',
    name: 'home',
    redirect: () => {
      return {name: 'dashboard', query: {refresh: 20}}
    }
  }
}
else {
  startPageRoute = {
    path: '/',
    name: 'home',
    component: () => {
      return import('@/views/Home.vue')
    },
  }
}

// Landing pages and resources (blogs, tutorials) are only part of the website build, the
// dashboard embedded in the Mokapi binary links to mokapi.io instead.
const isWebsite = import.meta.env.VITE_WEBSITE === 'true'
const websitePages: RouteRecordRaw[] = isWebsite ? [
  {
    path: '/home',
    component: () => import('@/views/Home.vue')
  },
  {
    path: '/http',
    component: () => import('@/views/Http.vue')
  },
  {
    path: '/kafka',
    component: () => import('@/views/Kafka.vue')
  },
  {
    path: '/mqtt',
    component: () => import('@/views/Mqtt.vue')
  },
  {
    path: '/websocket',
    component: () => import('@/views/Websocket.vue')
  },
  {
    path: '/ldap',
    component: () => import('@/views/Ldap.vue')
  },
  {
    path: '/mail',
    component: () => import('@/views/Mail.vue')
  },
  {
    path: '/compare',
    component: () => import('@/views/Compare.vue')
  },
  {
    path: '/compare/:tool',
    name: 'compare-tool',
    component: () => import('@/views/CompareTool.vue'),
    // The tools come from the data files, so there is no second list of valid ids to maintain
    beforeEnter: (to) => findCompareTool(String(to.params.tool)) ? true : notFoundLocation(to),
  },
] : []
const websiteResources: RouteRecordRaw[] = isWebsite ? [
  {
    path: '/resources',
    component: () => import('@/views/DocsView.vue'),
    children: [
      {
        path: ':level1/:level2?/:level3?/:level4?',
        name: 'resources',
        component: () => import('@/views/DocsView.vue')
      },
    ]
  },
] : []

const router = createRouter({
  history: import.meta.env.SSR ? createMemoryHistory(base) : createWebHistory(base),
  scrollBehavior: async (to, from, savedPosition) => {
    if (savedPosition) {
      return savedPosition
    }

    if (isOnlySelectionChange(to, from)) {
      return false
    }

    if (to.hash) {
      const target = await waitForElement(to.hash)
      if (target) {
        // if anchor is set go to element, below the fixed header (the router ignores scroll-margin-top)
        return {
          el: target,
          top: parseFloat(getComputedStyle(target).scrollMarginTop) || 0,
          behavior: 'smooth' as const,
        }
      }
    }

    const sameRoute =
      to.path === from.path &&
      JSON.stringify(to.query) === JSON.stringify(from.query) &&
      JSON.stringify(to.params) === JSON.stringify(from.params)

    if (sameRoute) {
      // only hash changed → keep scroll position
      return false
    }

    // always scroll to top
    return { top: 0 }
  },
  routes: [
    startPageRoute,
    ...websitePages,
    {
      path: '/docs/examples/:pathMatch(.*)*',
      redirect: to => {
        if (typeof to.params.pathMatch === 'string') {
          return `/resources/${to.params.pathMatch}`
        }
        return `/resources/${to.params.pathMatch!.join('/')}`
      }
    },
    {
      path: '/docs/resources/:pathMatch(.*)*',
      redirect: to => {
        if (typeof to.params.pathMatch === 'string') {
          return `/resources/${to.params.pathMatch}`
        }
        return `/resources/${to.params.pathMatch!.join('/')}`
      }
    },
    {
      path: '/docs/guides/:pathMatch(.*)*',
      redirect: to => {
        if (typeof to.params.pathMatch === 'string') {
          return `/docs/${to.params.pathMatch}`
        }
        return `/docs/${to.params.pathMatch!.join('/')}`
      }
    },
    {
      path: '/docs',
      redirect: ({
        name: 'docs',
        params: { level1: 'welcome' }
      }),
       children: [
        {
          path: ':level1/:level2?/:level3?/:level4?',
          name: 'docs',
          component: () => import('@/views/DocsView.vue')
        },
      ]
    },
    ...websiteResources,
    {
      path: '/:pathMatch(.*)*',
      name: 'not-found',
      component: () => import('@/views/PageNotFound.vue'),
      meta: { noindex: true }
    }
  ]
})

// add refresh query parameter if clicked link does not have it but current route has it
router.beforeEach((to, from) => {
  if (!to.path.startsWith('/dashboard') || to.path.startsWith('/dashboard-demo')) {
    return 
  }
        
  const hadRefresh = !!from.query.refresh;
  const hasRefresh = !!to.query.refresh;

  if (hadRefresh && !hasRefresh) {
    return{
      path: to.path,
      query: {
        ...to.query,
        refresh: from.query.refresh
      },
      hash: to.hash,
    }
  }
});

if (import.meta.env.VITE_DASHBOARD === 'true') {
  router.addRoute(createDashboardRoute('live'));
}
if (import.meta.env.VITE_USE_DEMO === 'true') {
  router.addRoute(createDashboardRoute('demo'));
}


export default router

export function useRouter() {
  return router
}

// getElementById, not querySelector: an id like "1-define-a-server" is no valid CSS selector
function waitForElement(hash: string, timeout = 2000): Promise<HTMLElement | null> {
  return new Promise<HTMLElement | null>((resolve) => {
    const start = Date.now()

    const check = () => {
      try {
        const element = document.getElementById(decodeURIComponent(hash.slice(1)))
        if (element) {
          resolve(element)
        } else if (Date.now() - start > timeout) {
          resolve(null)
        } else {
          requestAnimationFrame(check)
        }
      } catch {
        resolve(null)
      }
    }

    check()
  })
}

// to.path is encoded and the router encodes the params again
function decodeSegment(segment: string): string {
  try {
    return decodeURIComponent(segment)
  } catch {
    return segment // malformed escape, e.g. /100%
  }
}

function notFoundLocation(to: RouteLocationNormalized) {
  const pathMatch = to.path.slice(1).split('/').map(decodeSegment)
  return { name: 'not-found', params: { pathMatch }, query: to.query, hash: to.hash }
}

// 404.html is what the web server answers for every unknown URL, also for /docs/foo, which the router
// would match to DocsView. Its first navigation goes to the generic not found page instead, so the
// client keeps the pre-rendered page. A guard runs before the lazy view of the matched route loads.
if (!import.meta.env.SSR && document.getElementById('app')?.hasAttribute('data-not-found')) {
  const removeGuard = router.beforeEach((to) => {
    removeGuard()
    if (to.name !== 'not-found') {
      return { ...notFoundLocation(to), replace: true }
    }
  })
}

router.afterEach((to) => {
  if (to.meta.noindex) {
    setHeadTag({ selector: 'meta[name="robots"]', tagName: 'meta', attributes: { name: 'robots', content: 'noindex' } })
  } else {
    removeHeadTag('meta[name="robots"]')
  }
})
