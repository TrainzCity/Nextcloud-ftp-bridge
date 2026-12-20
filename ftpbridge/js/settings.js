'use strict'
document.addEventListener('submit', async event => {
    const form = event.target
    const panel = form.closest('.ftpbridge')
    if (!panel) return
    event.preventDefault()
    const status = form.querySelector('[role=status]')
    const button = form.querySelector('button')
    const body = Object.fromEntries(new FormData(form))
    if (panel.dataset.role === 'admin') {
        body.explicit = Number(body.explicit)
        body.implicit = Number(body.implicit)
        body.anonymous = Number(body.anonymous)
    }
    button.disabled = true
    status.textContent = ''
    try {
        const response = await fetch(OC.getRootPath() + '/ocs/v2.php/apps/ftpbridge/api/v1/' + panel.dataset.role + '?format=json', {
            method: 'PUT',
            headers: {
                'Content-Type': 'application/json',
                'OCS-APIRequest': 'true',
                requesttoken: OC.requestToken,
            },
            body: JSON.stringify(body),
        })
        const { ocs } = await response.json()
        if (!response.ok || ocs.meta.status !== 'ok') throw new Error()
        const effective = panel.querySelector('[data-effective]')
        if (effective) effective.textContent = form.elements.mode.querySelector('option[value="' + ocs.data.effective + '"]').textContent
        status.classList.remove('failed')
        status.textContent = status.dataset.saved
    } catch {
        status.classList.add('failed')
        status.textContent = status.dataset.error
    } finally {
        button.disabled = false
    }
})
