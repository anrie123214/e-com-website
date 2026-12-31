(() => {
    const methods = document.querySelector('.payment-methods')
    const card = methods.querySelector('[value="card"]')
    const panel = document.querySelector('#card-details')
    const template = document.querySelector('#card-template')
    const order = document.querySelector('#place-order')
    const codSubmit = document.querySelector('#cod-submit')
    card.disabled = false

    const visa = { id: 'visa', name: 'Visa', code: 'CVV', examples: ['4242424242424242'] }
    const mastercard = { id: 'mastercard', name: 'Mastercard', code: 'CVC', examples: ['5555555555554444', '2223003122003222'] }
    const amex = { id: 'amex', name: 'American Express', code: 'CID', examples: ['378282246310005'] }

    function detectBrand(digits) {
        if (digits.startsWith('4')) return visa
        if (/^3[47]/.test(digits)) return amex
        const prefix = Number(digits.slice(0, 4))
        if (/^5[1-5]/.test(digits) || (prefix >= 2221 && prefix <= 2720)) return mastercard
        return null
    }

    function passesLuhn(digits) {
        let sum = 0
        let double = false
        for (let i = digits.length - 1; i >= 0; i--) {
            const digit = Number(digits[i]) * (double ? 2 : 1)
            sum += digit > 9 ? digit - 9 : digit
            double = !double
        }
        return sum % 10 === 0
    }

    function updateBrand(brand) {
        const badge = panel.querySelector('#card-brand')
        const id = brand?.id ?? ''
        if ((badge.dataset.brand ?? '') === id) return
        badge.dataset.brand = id
        badge.textContent = brand?.name ?? ''
        panel.querySelector('#card-number').maxLength = brand === amex ? 17 : 19
        panel.querySelector('#card-code-label').textContent = brand?.code ?? 'CVV'
        const code = panel.querySelector('#card-cvv')
        code.maxLength = brand === amex ? 4 : 3
        code.placeholder = '•'.repeat(code.maxLength)
        code.value = ''
        code.removeAttribute('aria-invalid')
        panel.querySelector('#cvv-error').textContent = ''
    }

    // Only swap the local, empty template. No form data goes through HTMX.
    function showMethod() {
        panel.replaceChildren()
        codSubmit.hidden = card.checked
        if (card.checked) {
            htmx.swap({ sourceElement: card, target: panel, text: template.innerHTML, swap: 'innerHTML', transition: false })
        }
    }

    methods.addEventListener('change', showMethod)
    window.addEventListener('pagehide', () => panel.replaceChildren())
    window.addEventListener('pageshow', () => {
        codSubmit.disabled = false
        if (card.checked !== !!panel.firstElementChild) showMethod()
    })

    function errorFor(field) {
        const value = field.value.trim()
        if (!value) return 'This field is required.'
        switch (field.id) {
            case 'card-holder':
                if (!/^\p{L}[\p{L}\p{M} .’'-]*$/u.test(value)) return 'Enter a name using letters, spaces or punctuation.'
                break
            case 'card-number': {
                const digits = value.replaceAll(' ', '')
                const brand = detectBrand(digits)
                if (!brand) return 'Use a Visa, Mastercard or American Express test number.'
                const length = brand === amex ? 15 : 16
                if (digits.length !== length) return 'Enter all ' + length + ' digits.'
                if (!passesLuhn(digits)) return 'Check the card number for a mistyped digit.'
                if (!brand.examples.includes(digits)) return 'Use a number from the test card list.'
                break
            }
            case 'card-expiry': {
                const match = /^(0[1-9]|1[0-2])\/(\d{2})$/.exec(value)
                if (!match) return 'Use MM/YY with a month from 01 to 12.'
                // A card is valid through the last day of its expiry month.
                if (new Date(2000 + Number(match[2]), Number(match[1]), 1) <= new Date()) return 'This date has expired.'
                break
            }
            case 'card-cvv': {
                const code = field.maxLength === 4 ? '1234' : '123'
                if (value !== code) return 'Use the demo code ' + code + '.'
                break
            }
            case 'card-postal':
                if (!/^[\p{L}\d][\p{L}\d -]{1,18}[\p{L}\d]$/u.test(value)) return 'Enter a valid billing postal code.'
                break
        }
        return ''
    }

    function validate(field) {
        const error = errorFor(field)
        field.setAttribute('aria-invalid', String(!!error))
        field.nextElementSibling.textContent = error
        return !error
    }

    function allowedCharacters(id, text) {
        switch (id) {
            case 'card-holder': return text.replace(/[^\p{L}\p{M} .’'-]/gu, '')
            case 'card-postal': return text.replace(/[^\p{L}\d -]/gu, '')
            default: return text.replace(/\D/g, '')
        }
    }

    function formatValue(id, text) {
        const value = allowedCharacters(id, text)
        switch (id) {
            case 'card-number':
                if (detectBrand(value) === amex) {
                    return value.slice(0, 15).replace(/^(\d{4})(\d{1,6})(\d*)$/, '$1 $2 $3').trimEnd()
                }
                return value.slice(0, 16).replace(/(\d{4})(?=\d)/g, '$1 ')
            case 'card-expiry': return value.slice(0, 4).replace(/^(\d{2})(\d)/, '$1/$2')
            case 'card-holder': return value.replace(/^[^\p{L}]+/u, '')
            case 'card-postal': return value.replace(/^[ -]+/, '')
            default: return value
        }
    }

    panel.addEventListener('beforeinput', (event) => {
        if (event.isComposing || !event.data || event.inputType !== 'insertText') return
        if (!allowedCharacters(event.target.id, event.data)) event.preventDefault()
    })

    // Filter before the browser applies maxlength so a mixed paste keeps the valid digits.
    panel.addEventListener('paste', (event) => {
        const field = event.target
        if (!field.matches('input') || !event.clipboardData) return
        event.preventDefault()
        const text = allowedCharacters(field.id, event.clipboardData.getData('text/plain'))
        if (!text) return
        const room = field.maxLength - field.value.length + field.selectionEnd - field.selectionStart
        field.setRangeText(text.slice(0, room), field.selectionStart, field.selectionEnd, 'end')
        field.dispatchEvent(new Event('input', { bubbles: true }))
    })

    function updateField(field) {
        const formatted = formatValue(field.id, field.value)
        if (formatted !== field.value) {
            const caret = formatValue(field.id, field.value.slice(0, field.selectionStart)).length
            field.value = formatted
            field.setSelectionRange(caret, caret)
        }
        if (field.id === 'card-number') {
            updateBrand(detectBrand(formatted.replaceAll(' ', '')))
            if (formatted.length === field.maxLength) return validate(field)
        }
        if (field.getAttribute('aria-invalid') === 'true') validate(field)
    }

    panel.addEventListener('input', (event) => {
        if (!event.isComposing) updateField(event.target)
    })
    panel.addEventListener('compositionend', (event) => updateField(event.target))

    panel.addEventListener('focusout', ({ target }) => {
        if (target.matches('input') && target.value) validate(target)
    })

    panel.addEventListener('submit', (event) => {
        event.preventDefault()
        const form = event.target
        const invalid = Array.from(form.querySelectorAll('input')).filter(field => !validate(field))
        if (invalid.length) {
            invalid[0].focus()
            return
        }
        // The separate order form carries only the selected method and reference.
        form.reset()
        form.querySelector('button').disabled = true
        order.requestSubmit()
    })

    order.addEventListener('submit', (event) => {
        if (card.checked && event.submitter === codSubmit) {
            event.preventDefault()
            return
        }
        codSubmit.disabled = true
    })
})()
