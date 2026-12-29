document.addEventListener('DOMContentLoaded', () => {
    if (window.location.hash === '#forgot-password') {
        document.querySelector('[hx-get="/forgot-password"]')?.click()
    }

    const form = document.querySelector('[data-create-account-form]')
    if (!form) return

    const nameInput = form.querySelector('[name="full_name"]')
    const emailInput = form.querySelector('[name="email"]')
    const passwordInput = form.querySelector('[name="password"]')
    const confirmationInput = form.querySelector('[name="password_confirmation"]')
    const nameError = form.querySelector('#create-name-error')
    const submit = form.querySelector('button[type="submit"]')
    if (!nameInput || !emailInput || !passwordInput || !confirmationInput || !nameError || !submit) return

    const hasLetter = (value) => /\p{L}/u.test(value)
    const validName = (value) => {
        if (!value || !hasLetter(value)) return false

        for (const character of value) {
            if (/\p{L}/u.test(character) || /\p{M}/u.test(character)) continue
            if (character === ' ' || character === '-' || character === "'" || character === '’') continue
            return false
        }
        return true
    }

    const validEmail = (value) => {
        if (!emailInput.checkValidity()) return false
        if (value.split('@').length !== 2) return false

        const [localPart, domain] = value.split('@')
        return localPart !== '' && domain !== '' && domain.includes('.') &&
            !domain.startsWith('.') && !domain.endsWith('.') && !domain.includes('..')
    }

    const updateSubmitState = () => {
        const name = nameInput.value.trim()
        const email = emailInput.value.trim().toLowerCase()
        const password = passwordInput.value
        const confirmation = confirmationInput.value
        const passwordLength = Array.from(password).length
        const passwordBytes = new TextEncoder().encode(password).length

        const nameLength = Array.from(name).length
        const nameIsValid = validName(name) && nameLength > 6 && nameLength <= 150
        if (name !== '' && !nameIsValid) {
            nameError.textContent = nameLength <= 6
                ? 'Your name must be at least 7 characters.'
                : nameLength > 150
                ? 'Your name must be 150 characters or fewer.'
                : 'Use letters, spaces, hyphens, or apostrophes only.'
        } else {
            nameError.textContent = ''
        }

        submit.disabled = !nameIsValid || !validEmail(email) ||
            passwordLength < 8 || passwordBytes > 72 || password !== confirmation
    }

    form.querySelectorAll('[data-create-account-field]').forEach((field) => {
        field.addEventListener('input', updateSubmitState)
    })
    updateSubmitState()
})
