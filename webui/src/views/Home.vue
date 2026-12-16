<script setup lang="ts">
import { removeStructuredData, useMeta, useStructuredData } from '@/composables/meta'
import { graph, organizationNode, softwareApplicationNode, websiteNode } from '@/composables/structured-data'
import Footer from '@/components/Footer.vue'
import { ref, onMounted, onUnmounted } from 'vue'
import ImageDialog from '@/components/ImageDialog.vue'
import { isValidImage } from '@/composables/image-dialog'
import dashboardOverviewImage from '@/assets/docs/get-started/dashboard-overview-mock-api.png'

const title = 'Mokapi: Open-Source Mock API Tool & API Simulation'
const description = `Simulate HTTP, Kafka, MQTT, WebSocket, LDAP and mail APIs locally. Open-source mock API tool driven by OpenAPI and AsyncAPI specs.`

useMeta(title, description, 'https://mokapi.io')
const homeGraph = (version: string) => graph(organizationNode(), websiteNode(), softwareApplicationNode(version))
// the GitHub release below replaces the version once it is known, the static page has this one
useStructuredData(homeGraph(APP_VERSION))

const image = ref<HTMLImageElement | undefined>();
const showImageDialog = ref<boolean>(false)
const github = ref<{ stars: string | null, release: string | null}>({stars: null, release: null})

// the GitHub response may arrive after the page was left, it must not bring the JSON-LD back
let unmounted = false
onUnmounted(() => {
  unmounted = true
  removeStructuredData()
})

onMounted(async () => {
  try {
      const [repoRes, releaseRes] = await Promise.all([
        fetch('https://api.github.com/repos/marle3003/mokapi'),
        fetch('https://api.github.com/repos/marle3003/mokapi/releases/latest')
      ])

      const repo = await repoRes.json()
      const release = await releaseRes.json()
      if (unmounted) {
        return
      }

      github.value.stars = repo.stargazers_count
      github.value.release = release.tag_name

      useStructuredData(homeGraph(release.tag_name?.substring(1) ?? '0.44.0'))
    } catch (e) {
      console.warn('GitHub API unavailable', e)
    }
})
function showImage(evt: MouseEvent) {
  const [isValid, target] = isValidImage(evt.target)
  if (!isValid) {
    return
  }
  image.value = target
  showImageDialog.value = true
}
</script>

<template>
  <main class="home" @click="showImage($event)">
    <section class="py-5">
      <div class="container">
        <div class="row hero-title justify-content-center">
          <div class="col-12 col-lg-6 px-0">
            
            <h1>The Open-Source Mock API Tool Across Protocols</h1>
            <div class="badge-list mb-3" role="list" aria-label="Supported protocols">
              <router-link :to="{ path: '/http' }">
                <span class="badge" aria-label="HTTP API Support">HTTP</span>
              </router-link>
              <router-link :to="{ path: '/kafka' }">
                <span class="badge" aria-label="Kafka Support">Kafka</span>
              </router-link>
              <router-link :to="{ path: '/mqtt' }">
                <span class="badge" aria-label="MQTT Support">MQTT</span>
              </router-link>
              <router-link :to="{ path: '/websocket' }">
                <span class="badge" aria-label="WebSocket Support">WebSocket</span>
              </router-link>
              <router-link :to="{ path: '/ldap' }">
                <span class="badge" aria-label="LDAP Support">LDAP</span>
              </router-link>
              <router-link :to="{ path: '/mail' }">
                <span class="badge" aria-label="Email Support">SMTP / IMAP</span>
              </router-link>
            </div>            
            <p class="lead description">
              Mokapi is an open-source, local-first <strong>mock API tool</strong> to develop and test faster. 
              Simulate complete environments driven by OpenAPI and AsyncAPI specifications without external dependencies.
              <span class="fst-italic d-block mt-2" style="font-size: 0.95rem;">
                Free, open-source, and fully under your control.
              </span>
            </p>
            <p class="d-none d-md-block">
              <router-link :to="{ path: '/docs/get-started/installation' }" class="btn btn-primary me-2">
                Get Started
              </router-link>
              <a href="#demo" class="btn btn-primary">
                See Demo
              </a>
            </p>
          </div>
          <div class="col-12 col-lg-5">
            <img 
              src="/logo.png" 
              alt="Mokapi logo - open-source multi-protocol mock API tool" 
              title="Mokapi – Modern API Mocking" 
              class="mx-auto d-block no-dialog"
              loading="eager"
            />
            <div class="text-center github-meta">
              <a
                href="https://github.com/marle3003/mokapi"
                target="_blank"
                rel="noopener"
                aria-label="Mokapi on GitHub"
              >
                <span class="bi bi-github release"></span>
                <span class="release">{{ github.release }}</span>
                ·
                <span class="stars">
                  <span class="bi bi-star-fill"></span>
                  {{ github.stars }}
                </span>
              </a>
            </div>
          </div>
          <div class="col-12 d-block d-md-none">
            <p style="margin-top: 2rem;">
                <router-link :to="{ path: '/docs/get-started/installation' }" class="btn btn-primary me-2">
                  Get Started
                </router-link>
                <a href="#demo" class="btn btn-primary">
                  See Demo
                </a>
              </p>
          </div>
        </div>
      </div>
    </section>

    <section class="py-5 quick-start-section">
      <div class="container">
        <div class="row justify-content-center">
          <div class="col-12 col-lg-10">
            <div class="text-center">
              <h2 class="mb-3">Spin up your Mock API in seconds</h2>
              <div class="d-flex justify-content-center flex-wrap">
                <pre class="quick-start-code"><code lang="bash">npx go-mokapi https://petstore31.swagger.io/api/v31/openapi.json</code></pre>
              </div>
              <p class="text-muted mb-0 quick-start-desc">
                Instantly start a <strong>local mock API server</strong> using Swagger's Petstore specification and begin testing.
              </p>
            </div>
          </div>
        </div>
      </div>
    </section>

    <section class="py-5">
      <div class="container">
        <div class="row align-items-center">

          <div class="col-12 col-lg-6 d-flex justify-content-center">
            <img
              src="/mokapi-using-as-proxy.png"
              alt="Diagram showing Mokapi acting as a proxy between clients and backends, validating API contracts, and simulating services like HTTP, Kafka, MQTT, WebSocket, LDAP, or mail servers."
              class="img-fluid"
            />
          </div>

          <div class="col-12 col-lg-6 text-center text-lg-start mb-4 mb-lg-0">
            <h2 class="mb-3">Multi-Protocol API Simulation</h2>
            <p class="lead">
              Mokapi helps you test and develop faster by simulating APIs and services in any environment —
              locally, in CI pipelines, or in staging and test environments.
              It supports <strong>HTTP, Kafka, MQTT, WebSocket, LDAP, SMTP/IMAP</strong>, providing realistic mocks
              to test workflows, edge cases, and integrations without relying on live systems.
            </p>
          </div>

        </div>
      </div>
    </section>

    <section class="py-5 text-center">
      <div class="container">

        <h2 class="mb-3">Go Beyond HTTP: Native Kafka Mocking</h2>
        <p class="lead mb-4 text">
          Mokapi covers your entire architecture. While providing robust multi-protocol mock API tools,
      it allows you to test complete, distributed systems, not just individual REST endpoints.
        </p>

        <div class="row g-4 text-start">

          <div class="col-sm-3">
            <div class="card h-100 shadow-sm border-0 accented">
              <div class="card-inner">
                <router-link :to="{path: '/http'}" class="d-flex flex-column h-100">
                  <div class="card-body d-flex flex-column">
                    <h3 class="card-title mt-0 mb-3">HTTP & REST API Mocking</h3>
                    <p class="card-text">
                      Simulate local REST endpoints driven by OpenAPI to develop and test clients
                      without waiting for real backend services.
                    </p>
                    <div class="icon-link cta mt-auto align-self-start">Learn more 
                      <span class="bi bi-chevron-right"></span>
                      <span class="bi bi-arrow-right hover"></span>
                    </div>
                  </div>
                </router-link>
              </div>
            </div>
          </div>

          <div class="col-sm-3">
            <div class="card h-100 shadow-sm border-0 accented">
              <div class="card-inner">
                <router-link :to="{path: '/kafka'}" class="d-flex flex-column h-100">
                  <div class="card-body d-flex flex-column">
                    <h3 class="card-title mt-0 mb-3">Kafka Event Mocking & Simulation</h3>
                    <p class="card-text">
                      Mock Kafka topics and message streams via AsyncAPI to test
                      event-driven systems and service interactions locally.
                    </p>
                    <div class="icon-link cta mt-auto align-self-start">Learn more 
                      <span class="bi bi-chevron-right"></span>
                      <span class="bi bi-arrow-right hover"></span>
                    </div>
                  </div>
                </router-link>
              </div>
            </div>
          </div>
          <div class="col-sm-3">
            <div class="card h-100 shadow-sm border-0 accented">
              <div class="card-inner">
                <router-link :to="{path: '/ldap'}" class="d-flex flex-column h-100">
                  <div class="card-body d-flex flex-column">
                    <h3 class="card-title mt-0 mb-3">LDAP Server Mocking</h3>
                    <p class="card-text">
                      Simulate directory and authentication services
                      to test user access, roles, and permissions safely in your environment.
                    </p>
                    <div class="icon-link cta mt-auto align-self-start">Learn more 
                      <span class="bi bi-chevron-right"></span>
                      <span class="bi bi-arrow-right hover"></span>
                    </div>
                  </div>
                </router-link>
              </div>
            </div>
          </div>
          <div class="col-sm-3">
            <div class="card h-100 shadow-sm border-0 accented">
              <div class="card-inner">
                <router-link :to="{path: '/mail'}" class="d-flex flex-column h-100">
                  <div class="card-body d-flex flex-column">
                    <h3 class="card-title mt-0 mb-3">SMTP & IMAP Mail Mocking</h3>
                    <p class="card-text">
                      Test full email workflows by simulating local SMTP and IMAP servers
                      without the risk of sending real messages.
                    </p>
                    <div class="icon-link cta mt-auto align-self-start">Learn more 
                      <span class="bi bi-chevron-right"></span>
                      <span class="bi bi-arrow-right hover"></span>
                    </div>
                  </div>
                </router-link>
              </div>
            </div> 
          </div>
        </div>
      </div>
    </section>

    <section class="py-5">
      <div class="container text-center">

        <h2 class="mb-3">Why Teams Use Mokapi</h2>
        <p class="lead fst-italic mb-4 text">
          Stop waiting for backends. Stop fighting flaky external APIs. Start shipping with confidence.
        </p>

        <div class="row g-4 mt-4">
          <div class="col-md-4">
            <span class="bi bi-rocket-takeoff display-5 mb-3 d-block icon"></span>
            <h3>Develop Without Waiting</h3>
            <p>
              Mock HTTP APIs, Kafka and MQTT topics, WebSocket channels, LDAP directories, or mail servers
              so development never blocks on missing or unstable backends.
            </p>
          </div>
          <div class="col-md-4">
            <span class="bi bi-check2-square display-5 mb-3 d-block icon"></span>
            <h3>Test Real Workflows</h3>
            <p>
              Simulate edge cases, error conditions, and complex scenarios
              that are hard or impossible to trigger with live systems.
            </p>
          </div>
          <div class="col-md-4">
            <span class="bi bi-gear display-5 mb-3 d-block icon"></span>
            <h3>Ship With Confidence</h3>
            <p>
              Validate API contracts automatically in CI/CD pipelines,
              catching breaking changes before they reach production.
            </p>
          </div>
        </div>
          <div class="text-center mt-5" data-v-75430ed5="">
            <p class="text-muted">
              Evaluating alternatives? 
              <a href="/compare">See how Mokapi compares to WireMock, Microcks, Postman, and others →</a>
            </p>
          </div>
      </div>
    </section>

    <section class="py-5 text-center feature">
      <div class="container">

        <h2 class="mb-3">Key Capabilities & Specifications</h2>
        <p class="lead text">
          Powerful capabilities that make Mokapi flexible, controllable, and reliable in any environment.
        </p>

        <!-- Dynamic API Mocking via JavaScript -->
        <div class="row pb-5 align-items-center">
          <div class="col-12 col-lg-6 order-lg-2 text-lg-start text-center">
            <h3>Dynamic API Mocking via JavaScript</h3>
            <p>
              Use JavaScript for dynamic API mocking to control how your mocks behave at runtime.
              Respond dynamically to headers, payloads, authentication,
              or message content — across HTTP, Kafka, MQTT, WebSocket, LDAP, and mail.
            </p>
            <p class="fst-italic">
              Simulate edge cases, conditional logic, errors, and real-world workflows
              without changing your API specifications.
            </p>
            <router-link :to="{ path: '/docs/javascript-api/overview' }" class="btn btn-outline-primary btn-sm mt-3 mb-3">
              Explore JavaScript API
            </router-link>
          </div>
          <div class="col-12 col-lg-6 order-lg-1 d-flex justify-content-center">
            <img src="/control-mock-api-everything.png" alt="JavaScript code showing how to mock an API realistically" />
          </div>
        </div>

        <!-- Built-in Mock Data Generator -->
        <div class="row pb-5 align-items-center">
          <div class="col-12 col-lg-6 order-lg-1 text-lg-start text-center">
            <h3>Built-in Mock Data Generator</h3>
            <p>
              Use the built-in mock data generator to create dynamic, lifelike data for your mocks. Simulate users, transactions, messages, and more to improve testing accuracy.
            </p>
            <p class="fst-italic">
              Produce realistic data to catch bugs early and test edge cases that rarely occur in production.
            </p>
            <router-link :to="{ path: '/docs/get-started/test-data' }" class="btn btn-outline-primary btn-sm mt-3 mb-3">
              Learn about Fake Data
            </router-link>
          </div>
          <div class="col-12 col-lg-6 order-lg-2 d-flex justify-content-center">
            <img src="/mock-realistic-test-data.png" alt="Mokapi dashboard showing the Faker explorer with the generated value and the node that produced each property." />
          </div>
        </div>

        <!-- Cloud-Native Deployment & CI/CD Pipelines -->
        <div class="row pb-5 align-items-center">
          <div class="col-12 col-lg-6 order-lg-2 text-lg-start text-center">
            <h3>Cloud-Native Deployment & CI/CD Pipelines</h3>
            <p>
              Run Mokapi in any environment: local development, Docker, cloud, or CI/CD pipelines. Test APIs seamlessly, wherever your services are deployed.
            </p>
            <p class="fst-italic">
              Ensure consistent testing across local development, CI/CD pipelines, and cloud environments.
            </p>
            <router-link :to="{ path: '/docs/get-started/running' }" class="btn btn-outline-primary btn-sm">
              Deployment Options
            </router-link>
          </div>
          <div class="col-12 col-lg-6 order-lg-1 d-flex justify-content-center">
            <img src="/run-mock-api-anywhere.png" alt="Log output starting Mokapi in a Docker image." />
          </div>
        </div>


        <!-- Declarative Mocks-as-Code Configuration -->
        <div class="row pb-5 align-items-center">
          <div class="col-12 col-lg-6 order-lg-1 text-lg-start text-center">
            <h3>Declarative Mocks-as-Code Configuration</h3>
            <p>
              Manage all API mocks, configurations, and behaviors as code. Track changes, simplify audits, and ensure consistency across environments.
            </p>
            <p class="fst-italic">
              Version-controlled mocks reduce errors, simplify audits, and make collaboration easier.
            </p>
            <router-link :to="{ path: '/docs/configuration/overview' }" class="btn btn-outline-primary btn-sm mt-3 mb-3">
              Configuration Guide
            </router-link>
          </div>
          <div class="col-12 col-lg-6 order-lg-2 d-flex justify-content-center">
            <img src="/mock-api-everything-as-code.png" alt="OpenAPI spec and scripts to generate mock data." />
          </div>
        </div>


        <!-- Runtime Overrides & API Contract Patching -->
        <div class="row pb-5 align-items-center">
          <div class="col-12 col-lg-6 order-lg-2 text-lg-start text-center">
            <h3>Runtime Overrides & API Contract Patching</h3>
            <p>
              Use patch files to modify API specs without touching the original. Apply changes at runtime with hot-reloading for flexible mock management.
            </p>
            <p class="fst-italic">
              Easily adapt mocks for specific environments or experiments without breaking the main API spec.
            </p>
            <router-link :to="{ path: '/docs/configuration/patching' }" class="btn btn-outline-primary btn-sm mt-3 mb-3">
              Learn About Patching
            </router-link>
          </div>
          <div class="col-12 col-lg-6 order-lg-1 d-flex justify-content-center">
            <img src="/patch-mock-api-configuration.png" alt="OpenAPI spec patched at runtime with additional files." />
          </div>
        </div>

        <!-- Real-Time API Mocking Dashboard -->
        <div class="row pb-5 align-items-center">
          <div class="col-12 col-lg-6 order-lg-1 text-lg-start text-center">
            <h3>Real-Time API Mocking Dashboard</h3>
            <p>
              Inspect requests, responses, logs, and generated example data as they happen.
              Mokapi’s dashboard gives you full visibility into your mocks during development and testing.
            </p>
            <p class="fst-italic">
              Gain real-time insight into requests, responses, and logs, making debugging and validation faster.
            </p>
            <div class="d-flex gap-2 justify-content-lg-start justify-content-center flex-wrap mt-3 mb-3">
              <a href="https://mokapi.io/dashboard-demo" class="btn btn-outline-primary btn-sm">
                  Live Dashboard Demo
              </a>

              <router-link :to="{ path: '/docs/get-started/dashboard' }" class="btn btn-outline-primary btn-sm">
                  How it works
              </router-link>
            </div>
          </div>
          <div class="col-12 col-lg-6 order-lg-2 d-flex justify-content-center">
            <img class="img-fluid shadow rounded" style="width:90%" :src="dashboardOverviewImage" alt="Mokapi dashboard showing all mocked APIs with metrics and logs." />
          </div>
        </div>

        <!-- Built-in MCP Server for AI Agents -->
        <div class="row mt-5 align-items-center">
          <div class="col-12 col-lg-6 order-lg-2 text-lg-start text-center">
            <h3>Built-in MCP Server for AI Agents</h3>
            <p>
              Connect your AI coding assistant directly to a running Mokapi instance using the 
              built-in <strong>Model Context Protocol (MCP) server</strong>. Ask plain-text questions about your API, 
              debug failed requests, and generate valid test data without leaving your editor.
            </p>
            <p class="fst-italic">
              Let your AI explore endpoints, analyze schema errors, and produce valid mock payloads in seconds.
            </p>
            <router-link :to="{ path: '/resources/blogs/mock-apis-with-mcp' }" class="btn btn-outline-primary btn-sm mt-3 mb-3">
              Explore AI & MCP Features
            </router-link>
          </div>
          <div class="col-12 col-lg-6 order-lg-1 d-flex justify-content-center">
            <img class="img-fluid shadow rounded" style="width:90%" src="/mokapi-mcp-copilot.png" alt="AI agent querying a Mokapi mock server via MCP to explore API endpoints and debug requests." />
          </div>
        </div>

      </div>
    </section>

    <section class="py-5">
      <div class="container">
        <h2 class="mb-3">Use Cases & Tutorials</h2>
        <p class="lead text-center text">
          Explore practical ways to mock APIs and services across protocols. Mokapi fits seamlessly in local development, CI pipelines, or cloud environments.
        </p>

        <div class="row row-cols-1 row-cols-md-2 g-4">

          <!-- REST API Tutorial -->
          <div class="col">
            <div class="card h-100 shadow-sm border-0">
              <div class="card-body d-flex flex-column">
                <h3 class="card-title">
                  <span class="icon me-2 bi-globe"></span>How to Mock REST APIs with OpenAPI
                </h3>
                <p>Learn how to mock an OpenAPI spec, configure Mokapi, and run it in Docker. Test REST endpoints without waiting for live APIs.</p>
                <a href="/resources/tutorials/get-started-with-rest-api" class="btn btn-outline-primary btn-sm mt-auto align-self-start">Start Tutorial</a>
              </div>
            </div>
          </div>

          <!-- Kafka Tutorial -->
          <div class="col">
            <div class="card h-100 shadow-sm border-0">
              <div class="card-body d-flex flex-column">
                <h3 class="card-title">
                  <span class="icon me-2 bi-lightning"></span>Kafka Mock Server Simulation via AsyncAPI
                </h3>
                <p>Test Kafka producers and consumers by mocking topics according to your AsyncAPI spec. Ensure reliable message generation without a live Kafka cluster.</p>
                <a href="/resources/tutorials/get-started-with-kafka" class="btn btn-outline-primary btn-sm mt-auto align-self-start">Start Tutorial</a>
              </div>
            </div>
          </div>

          <!-- LDAP Tutorial -->
          <div class="col">
            <div class="card h-100 shadow-sm border-0">
              <div class="card-body d-flex flex-column">
                <h3 class="card-title">
                  <span class="icon me-2 bi-person-check"></span>Mock LDAP Authentication
                </h3>
                <p>Step-by-step guide to mock LDAP login using Mokapi and Node.js. Test authentication flows without a real directory server.</p>
                <a href="/resources/tutorials/mock-ldap-authentication-in-node" class="btn btn-outline-primary btn-sm mt-auto align-self-start">Start Tutorial</a>
              </div>
            </div>
          </div>

          <!-- SMTP Tutorial -->
          <div class="col">
            <div class="card h-100 shadow-sm border-0">
              <div class="card-body d-flex flex-column">
                <h3 class="card-title">
                  <span class="icon me-2 bi-envelope-at-fill"></span>Mock SMTP Email Sending
                </h3>
                <p>Simulate an SMTP server and send test emails using Node.js. Perfect for validating email workflows without real mail servers.</p>
                <a href="/resources/tutorials/mock-smtp-server-send-mail-using-node" class="btn btn-outline-primary btn-sm mt-auto align-self-start">Start Tutorial</a>
              </div>
            </div>
          </div>

          <!-- Enforce API Contracts -->
          <div class="col-md-6 col-lg-6">
            <div class="card h-100 shadow-sm border-0">
              <div class="card-body d-flex flex-column">
                <h3 class="card-title">
                  <span class="icon me-2 bi-shield-check"></span>Enforce API Contracts
                </h3>
                <p>Validate HTTP requests and responses against OpenAPI specs to catch breaking changes early in development or testing.</p>
                <a href="/resources/blogs/guard-your-api-contracts" class="btn btn-outline-primary btn-sm mt-auto align-self-start">Read Article</a>
              </div>
            </div>
          </div>

          <!-- Record & Replay API Traffic -->
          <div class="col-md-6 col-lg-6">
            <div class="card h-100 shadow-sm border-0">
              <div class="card-body d-flex flex-column">
                <h3 class="card-title">
                  <span class="icon me-2 bi-stopwatch"></span>Record & Replay API Traffic
                </h3>
                <p>Capture real API interactions and replay them in tests. Build test suites from actual production behavior.</p>
                <a href="/resources/blogs/record-and-replay-api-interactions" class="btn btn-outline-primary btn-sm mt-auto align-self-start">Read Article</a>
              </div>
            </div>
          </div>
        </div> 

      </div>
    </section>
    
    <section class="py-5 mokapi-demo" id="demo">
      <div class="container">
        <div class="row">
          <h2 class="mb-3">See Mokapi in Action</h2>
          <p class="lead mb-4 text-center text">Explore how easily you can mock APIs and generate realistic data for testing</p>
        </div>

        <div class="d-flex content align-items-start align-items-stretch">
          <div class="nav flex-column nav-pills" role="tablist" aria-orientation="vertical">
            <ul class="nav-vertical mt-1">
              <li class="pb-3">
                <button class="active text-start w-100" id="init" data-bs-toggle="pill" data-bs-target="#action-init" type="button" role="tab" aria-controls="action-init" aria-selected="true">
                  <h3>Mocking Swagger's PetStore</h3>
                  <p class="mb-0">Quickly test APIs without writing backend code.</p>
                </button>
              </li>
              <li>
                <button class="text-start w-100" id="mock-data" data-bs-toggle="pill" data-bs-target="#action-mock-data" type="button" role="tab" aria-controls="action-mock-data">
                  <h3>Mock data that actually makes sense</h3>
                  <p class="mb-0">Generate realistic responses using schema and smart defaults.</p>
                </button>
              </li>
            </ul>
          </div>
          <div id="tab-demo" class="tab-content ms-lg-3 me-lg-3 ps-2 pe-2" style="max-width: 720px;" role="tablist">
            <div class="tab-pane fade show active" id="action-init" role="tabpanel" aria-labelledby="init">

              <!-- accordion button -->
              <button class="text-start w-100" id="heading-action-init" href="#collapse-action-init" data-bs-toggle="collapse" aria-expanded="true" aria-controls="collapse-action-init">
                <h3>Mocking Swagger's PetStore</h3>
                <p class="mb-0">Quickly test APIs without writing backend code.</p>
              </button>

              <!-- accordion content -->
              <div id="collapse-action-init" class="collapse show pt-lg-0 pt-3 position-relative" role="tabpanel" data-bs-parent="#tab-demo" aria-labelledby="heading-action-init">
                <video class="img-fluid" autoplay muted loop playsinline aria-label="Mocking a REST API and Sending HTTP Requests in Action" style="max-width: 100%; border-radius: 12px; box-shadow: 0 4px 8px rgba(0, 0, 0, 0.2);">
                  <source src="/mokapi-swagger-petstore.webm" type="video/webm">
                  <source src="/mokapi-swagger-petstore.mp4" type="video/mp4">
                </video>
                <div class="overlay d-none position-absolute top-0 start-0 w-100 h-100 bg-dark bg-opacity-50"></div>
                <a class="btn btn-outline-primary position-absolute top-50 start-50 translate-middle opacity-0 hover-visible" href="/resources/tutorials/get-started-with-rest-api">Get Started</a>
              </div>

            </div>
            <div class="tab-pane fade" id="action-mock-data" role="tabpanel" aria-labelledby="mock-data">

              <!-- accordion button -->
              <button class="text-start w-100 mt-3 collapsed" id="heading-action-mock-data" href="#collapse-action-mock-data" data-bs-toggle="collapse" aria-expanded="true" aria-controls="collapse-action-mock-data">
                <h3>Generate Mock Data That Makes Sense</h3>
                <p class="mb-0">Generate realistic responses using schema and smart defaults.</p>
              </button>

              <!-- accordion content -->
              <div id="collapse-action-mock-data" class="collapse pt-lg-0 pt-3 position-relative" role="tabpanel" data-bs-parent="#tab-demo" aria-labelledby="heading-action-mock-data">
                <video class="img-fluid" autoplay muted loop playsinline aria-label="Mokapi uses schema definitions and smart defaults to generate realistic and relevant data." style="max-width: 100%; border-radius: 12px; box-shadow: 0 4px 8px rgba(0, 0, 0, 0.2);">
                  <source src="/mock-realistic-data.webm" type="video/webm">
                  <source src="/mock-realistic-data.mp4" type="video/mp4">
                </video>
                <div class="overlay d-none position-absolute top-0 start-0 w-100 h-100 bg-dark bg-opacity-50"></div>
                <a class="btn btn-outline-primary position-absolute top-50 start-50 translate-middle opacity-0 hover-visible" href="/docs/get-started/test-data">Learn more</a>
              </div>
            </div>
          </div>
        </div>
      </div>
    </section>
  </main>
  <Footer></Footer>
  <ImageDialog v-model:show="showImageDialog" v-model:image="image" />
</template>

<style scoped>
.pb-6 {
  padding-bottom: 5rem;
}

@media only screen and (min-width: 600px)  {
  .mokapi-demo > .content {
    display: flex;
  }
  .mokapi-demo {
   .nav {
      display: block;
    }
    .tab-pane button {
      display: none !important;
    }
    .collapse {
      display: block;
    }
  }
}

@media only screen and (max-width: 600px)  {
  .mokapi-demo > .content {
    display: block;
  }
  .mokapi-demo .nav {
    display: none;
  }
  .tab-pane {
    display: block !important;
    opacity: 1;
  }
}

.quick-start-code {
  background: #1a1a1a;
  color: #00ff00;
  padding: 1rem 1.5rem;
  border-radius: 6px;
  margin: 0;
  font-family: 'JetBrains Mono', 'Courier New', monospace;
  font-size: 0.9rem;
  max-width: 100%;
}

.quick-start-code code {
  word-break: break-word;
}

.quick-start-desc {
  font-size: 0.9rem;
  margin-top: 0.75rem;
}

ul.nav-vertical {
  padding: 0;
  margin: 0;
}
.nav-vertical li {
  list-style: none;
}
.mokapi-demo button {
  color: var(--bs-card-color);
  background-color: transparent;
  padding: 1.25rem;
  border-radius: 4px;
  border-color: var(--color-button-link-inactive);
}
.mokapi-demo button:hover, .mokapi-demo button.active, .mokapi-demo .tab-pane button:not(.collapsed) {
  color: var(--bs-card-color);
  border-color: var(--color-button-link);
}
.mokapi-demo button:hover {
  transform: scale(1.01)
}
.mokapi-demo button h3 {
  font-size: 1rem;
  margin: 0
}
.mokapi-demo button p {
  font-size: 0.88rem;
}
.tab-content .tab-pane {
  padding: 0;
}

.tab-content .collapse a {
  background-color: var(--color-background);
  z-index: 10;
}
.hover-visible {
  transition: opacity 0.3s ease;
}

.tab-content .collapse:hover .hover-visible {
  opacity: 1 !important;
}
.tab-content .collapse:hover .overlay {
  display: block !important;
}
</style>