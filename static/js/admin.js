(() => {
    const adminHeader = document.querySelector('.admin-page .site-header');
    if (adminHeader) {
        let previousScrollY = window.scrollY;
        window.addEventListener('scroll', () => {
            const currentScrollY = window.scrollY;
            if (currentScrollY <= 20 || currentScrollY < previousScrollY) {
                adminHeader.classList.remove('admin-header-hidden');
            } else if (currentScrollY > previousScrollY) {
                adminHeader.classList.add('admin-header-hidden');
            }
            previousScrollY = currentScrollY;
        }, {passive: true});
    }

    const bindProductForm = (root) => {
        const form = root.querySelector?.('.admin-form');
        const nameInput = root.querySelector?.('[data-product-name]');
        const nameError = root.querySelector?.('#product-name-error');
        const skuInput = root.querySelector?.('[data-product-sku]');
        const skuError = root.querySelector?.('#product-sku-error');
        const imagesInput = root.querySelector?.('[name="images"]');
        const submitButton = root.querySelector?.('.admin-submit');
        if (!form || !nameInput || !nameError || !skuInput || !skuError || !imagesInput || !submitButton || form.dataset.validationBound) return;

        form.dataset.validationBound = 'true';
        const validateName = () => {
            const value = nameInput.value.trim();
            const valid = value !== '' && [...value].every((character) => {
                return /[\p{L}\p{N}\s]/u.test(character);
            });

            nameInput.setAttribute('aria-invalid', valid ? 'false' : 'true');
            nameError.textContent = valid ? '' : 'Use only letters, numbers, and spaces.';
            return valid;
        };

        const validateSKU = () => {
            const value = skuInput.value.trim();
            const valid = value !== '' && [...value].every((character) => /[A-Z0-9-]/.test(character));

            skuInput.setAttribute('aria-invalid', valid ? 'false' : 'true');
            skuError.textContent = valid ? '' : 'Use only uppercase letters, numbers, and hyphens.';
            return valid;
        };

        const updateSubmitState = () => {
            const description = form.querySelector('[name="description"]');
            const parent = form.querySelector('[name="parent_id"]');
            const category = form.querySelector('[name="category_id"]');
            const price = form.querySelector('[name="price"]');
            const quantityOnHand = form.querySelector('[name="quantity_on_hand"]');
            const reservedQuantity = form.querySelector('[name="reserved_quantity"]');
            const imageCount = imagesInput.files?.length ?? 0;
            const descriptionLength = description?.value ? [...description.value.trim()].length : 0;
            const quantityOnHandValue = Number(quantityOnHand?.value);
            const reservedQuantityValue = Number(reservedQuantity?.value);
            const quantitiesValid = Number.isInteger(quantityOnHandValue) && quantityOnHandValue > 0 &&
                Number.isInteger(reservedQuantityValue) && reservedQuantityValue > 0 &&
                reservedQuantityValue <= quantityOnHandValue;
            const ready = validateNameValue(nameInput.value) &&
                validateSKUValue(skuInput.value) &&
                description?.value.trim() &&
                descriptionLength <= 500 &&
                imageCount > 0 &&
                parent?.value &&
                category?.value &&
                price?.value !== '' &&
                Number(price.value) >= 0 &&
                quantitiesValid;
            submitButton.disabled = !ready;
        };

        nameInput.addEventListener('input', () => { validateName(); updateSubmitState(); });
        skuInput.addEventListener('input', () => { validateSKU(); updateSubmitState(); });
        form.querySelectorAll('input, textarea, select').forEach((field) => {
            field.addEventListener('input', updateSubmitState);
            field.addEventListener('change', updateSubmitState);
        });
        form.addEventListener('submit', (event) => {
            if (!validateName() || !validateSKU()) {
                event.preventDefault();
                if (!validateName()) nameInput.focus();
                else skuInput.focus();
            }
        });
        updateSubmitState();
    };

    const bindInventoryQuantityInputs = (root) => {
        root.querySelectorAll?.('.inventory-quantity-input').forEach((input) => {
            if (input.dataset.quantityValidationBound) return;
            input.dataset.quantityValidationBound = 'true';
            input.addEventListener('input', () => {
                const digitsOnly = input.value.replace(/[^0-9]/g, '');
                if (input.value !== digitsOnly) input.value = digitsOnly;
            });
        });
    };

    const bindInventoryForm = (root) => {
        const form = root.querySelector?.('.inventory-quantity-form-page');
        const saveButton = form?.querySelector('.inventory-save');
        if (!form || !saveButton || form.dataset.changeTrackingBound) return;

        form.dataset.changeTrackingBound = 'true';
        const quantityInputs = [...form.querySelectorAll('.inventory-quantity-input')];
        const originalValues = quantityInputs.map((input) => input.value);
        const updateSaveState = () => {
            const hasChanges = quantityInputs.some((input, index) => input.value !== originalValues[index]);
            saveButton.disabled = !hasChanges;
        };

        quantityInputs.forEach((input) => {
            input.addEventListener('input', updateSaveState);
            input.addEventListener('change', updateSaveState);
        });
        updateSaveState();
    };

    const validateNameValue = (value) => {
        const trimmed = value.trim();
        return trimmed !== '' && [...trimmed].every((character) => /[\p{L}\p{N}\s]/u.test(character));
    };

    const validateSKUValue = (value) => {
        const trimmed = value.trim();
        return trimmed !== '' && [...trimmed].every((character) => /[A-Z0-9-]/.test(character));
    };

    bindProductForm(document);
    bindInventoryQuantityInputs(document);
    bindInventoryForm(document);
    document.addEventListener('htmx:after:swap', () => {
        bindProductForm(document);
        bindInventoryQuantityInputs(document);
        bindInventoryForm(document);
    });
    document.addEventListener('htmx:after:process', () => {
        bindProductForm(document);
        bindInventoryQuantityInputs(document);
        bindInventoryForm(document);
    });
})();
