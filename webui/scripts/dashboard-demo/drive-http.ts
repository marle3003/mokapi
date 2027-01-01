export async function driveHttp() {
  // the oldest request of the log is overridden, so its Trace shows an Override step. The override
  // is removed again, so no operation keeps a badge in the recording
  const override = 'http://localhost:8080/api/services/http/Swagger%20Petstore/override?' +
    new URLSearchParams({ method: 'get', path: '/pet/{petId}' })
  await fetch(override, {
    method: 'PUT',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ statusCode: 404, delay: 1500 })
  })
  await fetch('http://localhost/v2/pet/11', { headers: { Accept: 'application/json', api_key: 'demo' }})
  await fetch(override, { method: 'DELETE' })

  await fetch('http://localhost/v2/pet/10', { headers: { Accept: 'application/json', api_key: 'demo' }})
  await fetch('http://localhost/v2/pet', {
    method: 'POST',
    body: JSON.stringify({ name: 'Milo', photoUrls: [] }),
    headers: {
      Authorization: 'demo',
      'Content-Type': 'application/json'
    }
  });

  await fetch('http://localhost/v2/user/bmiller');

  // invalid request without password
  await fetch('http://localhost/v2/user/login?username=ajohnson');
  // valid
  await fetch('http://localhost/v2/user/login?username=ajohnson&password=anothersecretpassword456');
  // invalid password
  await fetch('http://localhost/v2/user/login?username=bmiller&password=12345');
  await fetch('http://localhost/v2/user/login?username=bmiller&password=mysecretpassword123');
  // request with script error
  await fetch('http://localhost/v2/user/login?username=bmiller&password=mysecretpassword123');
  // script error
  await fetch('http://localhost/v2/user/logout');

  // should only return pets with the given status.
  await fetch('http://localhost/v2/pet/findByStatus?status=available,pending', {
    headers: {
      Accept: 'application/xml',
      Authorization: 'demo'
    }
  });
  
  await fetch('http://localhost/v2/store/order/1')
  // rejected by the schema: quantity is not a number and there is no status "shipped", the dashboard
  // shows both violations
  await fetch('http://localhost/v2/store/order', {
    method: 'POST',
    headers: {
      Accept: 'application/json',
      'Content-Type': 'application/json',
    },
    body: JSON.stringify({
      id: 3,
      petId: 14921,
      quantity: 'two',
      status: 'shipped'
    })
  })
  await fetch('http://localhost/v2/store/order', {
    method: 'POST',
    headers: {
      Accept: 'application/json',
      'Content-Type': 'application/json',
    },
    body: JSON.stringify({
      id: 2,
      petId: 14921,
      quantity: 2,
      status: 'placed'
    })
  })
  // reading the body to the end keeps the request open until the stream is closed and logged
  const feed = await fetch('http://localhost/v2/store/order/2/events', { headers: { Accept: 'text/event-stream' } })
  await feed.text()
  // the order handler produces a second Kafka message after 2 s, the Timeline of the recording shows it
  await new Promise(resolve => setTimeout(resolve, 2500))
  await fetch('http://localhost/v2/store/order/2', {
    method: 'DELETE',
  })

  // sends the webhook newUser: once to the Petstore itself, once to a closed port (fails)
  await fetch('http://localhost/v2/user/createWithArray', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify([{ username: 'cdavis', email: 'chris.davis@example.com' }])
  })
}
