<script setup lang="ts">
import CodeBlock from '@/components/CodeBlock.vue'
import { useMeta } from '@/composables/meta'
import Footer from '@/components/Footer.vue'
import { isValidImage } from '@/composables/image-dialog'
import { ref } from 'vue'
import ImageDialog from '@/components/ImageDialog.vue'
import FaqSection from '@/components/FaqSection.vue'

const ldap = `dn: dc=mokapi,dc=io

dn: uid=awilliams,dc=mokapi,dc=io
cn: Alice Williams
uid: awilliams
userPassword: foo123

dn: uid=bmiller,dc=mokapi,dc=io
cn: Bob Miller
uid: bmiller
userPassword: bar123
`

const faq = [
  {
    question: 'What is a mock LDAP server?',
    answer: "A mock LDAP server answers bind, search and write requests from a directory that you define, so your application can run its login and user lookup code without Active Directory or OpenLDAP. Mokapi serves LDAP version 3. You describe the directory in a YAML file and in LDIF files, and your application connects to it like to any other LDAP server.",
  },
  {
    question: 'How do I start a mock LDAP server with Mokapi?',
    answer: "Create an ldap.yaml with a host such as :389 and a list of LDIF files, put your users and groups in an LDIF file, then run mokapi ldap.yaml. You can check it with ldapsearch, bind as one of the users, and watch every request in the dashboard. Mokapi watches the files and applies changes without a restart.",
  },
  {
    question: 'Which LDAP operations does the mock support?',
    answer: "Bind with simple authentication (anonymous bind works too), search with the scopes base, one level and subtree, compare, add, modify, delete and modifyDN. Search filters can combine and, or and not with equality, substring, presence and comparison matches, and the paged results control is supported. SASL is not supported. Changes that clients make are lost when you reload the configuration.",
  },
  {
    question: 'Can I test failed logins or read-only directories?',
    answer: "Yes. A JavaScript handler can reject a login although the password is correct, lock an account, change the entries of a search result, fail a request with a result code or refuse changes below a subtree. That lets you test how your application reacts to errors that a real directory rarely produces on demand.",
  },
]

const title = `Mock LDAP Server for Testing | Mokapi`
const description = `Spin up a lightweight LDAP mock server instantly. Test authentication flows, directory queries, and user roles locally or in CI without Active Directory.`
useMeta(title, description, "https://mokapi.io/ldap")

const image = ref<HTMLImageElement | undefined>();
const showImageDialog = ref<boolean>(false)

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
        <div class="row hero-title">
          <div class="col-12 col-lg-6">
            <h1>Mock LDAP Server for Testing</h1>
            <div class="badge-list mb-3" role="navigation" aria-label="API type navigation">
              <a href="/http"><span class="badge bg-secondary" aria-label="Go to HTTP API page">HTTP</span></a>
              <a href="/kafka"><span class="badge bg-secondary" aria-label="Go to Kafka API page">Kafka</span></a>
              <a href="/mqtt"><span class="badge bg-secondary" aria-label="Go to MQTT API page">MQTT</span></a>
              <a href="/websocket"><span class="badge bg-secondary" aria-label="Go to WebSocket API page">WebSocket</span></a>
              <span class="badge bg-primary" aria-current="page" aria-label="You are currently on the LDAP API page">LDAP</span>
              <a href="/mail"><span class="badge bg-secondary" aria-label="Go to Email API page">Email</span></a>
            </div>
            <p class="lead description">
              Mokapi provides a lightweight LDAP mock server to test login flows, directory queries, and
              authentication edge cases locally and in CI/CD pipelines — without Active Directory, OpenLDAP,
              or complex infrastructure setup.

              <span class="fst-italic d-block mt-2">
                Ideal for backend developers, QA engineers, and teams testing
                authentication-dependent systems.
              </span>
            </p>
            <p class="d-none d-md-block">
              <router-link :to="{ path: '/resources/tutorials/mock-ldap-authentication-in-node' }" class="btn btn-primary me-2">
                Get Started
              </router-link>
              <router-link :to="{ path: '/docs/ldap/overview' }" class="btn btn-primary me-2">
                Documentation
              </router-link>
            </p>
          </div>
          <div class="col-12 col-lg-5 justify-content-center">
            <img src="/logo.png" alt="Mokapi API Mock Tool" class="mx-auto d-block no-dialog" />
          </div>
          <div class="col-12 d-block d-md-none">
            <p style="margin-top: 2rem;">
                <router-link :to="{ path: '/resources/tutorials/mock-ldap-authentication-in-node' }" class="btn btn-primary me-2">
                  Get Started
                </router-link>
                <router-link :to="{ path: '/docs/ldap/overview' }" class="btn btn-primary me-2">
                  Documentation
                </router-link>
              </p>
          </div>
        </div>
      </div>
    </section>


    <section class="py-5 text-center">
      <div class="container">
        <h2>Why Use an LDAP Mock Server for Testing?</h2>
        <p class="lead mb-0 text">
          LDAP is critical for enterprise authentication, but difficult to test reliably in local dev and CI/CD.
        </p>
        <p class="mt-3 text">
          Mokapi lets you simulate directory services, user authentication flows, and permission edge cases 
          instantly. Eliminate the hassle of setting up, configuring, or maintaining a real OpenLDAP or Active Directory instance.
        </p>
      </div>
    </section>

    <section class="py-5 text-center">
      <div class="container">
        <h2>Mokapi LDAP Feature Capabilities</h2>
        <p class="lead mb-4 text">
          Execute full LDAP operations including authentication, directory queries, and entry modifications locally.
        </p>

        <div class="row g-4 mt-4">
          <div class="col-md-4">
            <span class="bi bi-person-badge display-5 mb-3 d-block icon"></span>
            <h3>LDAP Bind &amp; Authentication Testing</h3>
            <p>
              Validate login flows exactly as your application expects,
              including credentials, group membership, and permissions.
            </p>
          </div>
          <div class="col-md-4">
            <span class="bi bi-database display-5 mb-3 d-block icon"></span>
            <h3>LDAP Search &amp; Directory Queries</h3>
             <p>
              Mock realistic directory interactions such as searches,
              updates, and entry management to match real-world usage.
            </p>
          </div>
          <div class="col-md-4">
            <span class="bi bi-git display-5 mb-3 d-block icon"></span>
            <h3>Error Simulation &amp; Network Latency</h3>
            <p>
              Simulate failures, invalid credentials, latency, and custom responses
              to test how your system behaves under stress.
            </p>
          </div>
        </div>
      </div>
    </section>

    <section class="py-5">
      <div class="container">
        <h2 class="text-center mb-4">Advanced LDAP Simulation Capabilities</h2>
        <div class="row row-cols-1 row-cols-md-2 g-4">

          <div class="col">
            <div class="card h-100 shadow-sm border-0">
              <div class="card-body">
                <h3 class="card-title">
                  <span class="bi bi-server me-2 icon"></span>
                  100% Protocol Compliance 
                </h3>
                <p>
                  Simulate full LDAP directory server v3 behavior locally. Handle complex authentication flows, nested group queries, and entry updates seamlessly.
                </p>
                <p class="fst-italic">
                  This allows your application to interact with Mokapi exactly as it would with a real Active Directory or OpenLDAP server.
                </p>
              </div>
            </div>
          </div>

          <div class="col">
            <div class="card h-100 shadow-sm border-0">
              <div class="card-body">
                <h3 class="card-title">
                  <span class="bi bi-server me-2 icon"></span>Schema & DN Validation
                </h3>
                <p>
                  Validate attributes, object classes, and distinguished names
                  against your LDAP schema.
                </p>
                <p class="fst-italic mb-0">
                   Prevent broken authentication logic, malformed query filters, and directory issues before they hit production.
                </p>
              </div>
            </div>
          </div>

          <div class="col">
            <div class="card h-100 shadow-sm border-0">
              <div class="card-body">
                <h3 class="card-title">
                  <span class="bi bi-tools me-2 icon"></span>
                  Programmable JavaScript Overrides
                </h3>
                <p>
                  Control LDAP mock server responses programmatically using JavaScript to simulate runtime errors, credential lockouts, or custom routing logic.
                </p>
                <p class="fst-italic">
                  Test how your system behaves in real-world and failure scenarios
                  that are hard to reproduce with a live directory.
                </p>
              </div>
            </div>
          </div>

          <div class="col">
            <div class="card h-100 shadow-sm border-0">
              <div class="card-body">
                <h3 class="card-title">
                  <span class="bi bi-git me-2 icon"></span>
                  Automated Integration Testing 
                </h3>
                <p>
                  Spin up your LDAP mocks automatically in automated GitHub Actions, GitLab CI, or local Docker testing environments without external infrastructure.
                </p>
                <p class="fst-italic">
                  Catch deep authentication and authorization bugs early in development, completely offline and independent.
                </p>
              </div>
            </div>
          </div>

        </div>
      </div>
    </section>

    <section class="py-5">
      <div class="container">
        <h2>LDAP Use Cases</h2>
        <div class="row row-cols-1 row-cols-md-3 g-4">
          <div class="col">
            <div class="card h-100 shadow-sm border-0">
                <div class="card-body">
                  <h3 class="card-title">
                    <span class="bi bi-person-check me-2 icon"></span>
                    User Authentication
                  </h3>
                  <p class="card-text pb-4">
                    Test login flows, password policies, and group permissions.
                  </p>
                  <a href="resources/tutorials/mock-ldap-authentication-in-node" class="btn btn-outline-primary btn-sm">View Tutorial</a>
                </div>
            </div>
          </div>
          <div class="col">
            <div class="card h-100">
                <div class="card-body shadow-sm border-0">
                  <h3 class="card-title">
                    <span class="bi bi-people me-2 icon"></span>
                    Directory Testing
                  </h3>
                  <p class="card-text pb-4">Mock searches and group queries using LDIF imports.</p>
                  <a href="docs/ldap/quick-start" class="btn btn-outline-primary btn-sm">Quick Start</a>
                </div>
            </div>
          </div>
          <div class="col">
            <div class="card h-100">
                <div class="card-body shadow-sm border-0">
                  <h3 class="card-title align-middle">
                    <span class="bi bi-tools me-2 icon"></span>
                    Edge Case & Error Simulation
                  </h3>
                  <p class="card-text pb-4">Validate authentication behavior before deployment.</p>
                  <a href="resources/tutorials/running-mokapi-in-a-ci-cd-pipeline" class="btn btn-outline-primary btn-sm">Run in CI/CD</a>
                </div>
            </div>
          </div>
        </div>
      </div>
    </section>

    <section class="py-5 text-center">
      <div class="container">
        <div class="row">
          <div class="col-12">
            <h2>Inspect Authentication Flows</h2>
            <p class="lead mb-4 text">
              Understand exactly how clients interact with your LDAP mock.
            </p>
            <img src="/dashboard-ldap-mock.png" class="img-fluid rounded shadow" alt="LDAP requests and responses in the Mokapi dashboard" />
          </div>
        </div>
      </div>
    </section>

    <section class="py-5">
      <div class="container">
        <div class="row">
          <div class="col-12 justify-content-center">
            <h2>Define Realistic LDAP Data with LDIF</h2>
            <p class="lead mb-2 text-center text">
              Define users, groups, and attributes using standard LDIF files.
            </p>
            <p class="text-center mb-4 text">
              Reuse existing directory data and mirror production-like structures without manual setup.
            </p>
            <div class="mx-auto" style="max-width: 900px;">
              <CodeBlock :code="ldap" language="ldif" />
            </div>

            <div class="text-center mt-3">
              <router-link
                :to="{ path: '/docs/ldap/quick-start' }"
                class="btn btn-outline-primary btn-lg mt-3">
                Try LDIF Setup
              </router-link>
            </div>
          </div>
          </div>
        </div>
    </section>

    <FaqSection :items="faq" />
  </main>
  <Footer></Footer>
  <ImageDialog v-model:show="showImageDialog" v-model:image="image" />
</template>

<style scoped>
.home :deep(code.hljs) {
  padding: 12px;
}
</style>