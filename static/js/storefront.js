document.addEventListener('DOMContentLoaded', () => {
    document.querySelectorAll('.product-gallery').forEach((gallery) => {
        const slides = Array.from(gallery.querySelectorAll('.product-slide'))
        const thumbnails = Array.from(gallery.querySelectorAll('.product-thumbnail'))
        if (slides.length < 2) return

        let active = 0
        const show = (index) => {
            active = (index + slides.length) % slides.length
            slides.forEach((slide, slideIndex) => slide.classList.toggle('is-active', slideIndex === active))
            thumbnails.forEach((thumbnail, thumbnailIndex) => {
                const selected = thumbnailIndex === active
                thumbnail.classList.toggle('is-active', selected)
                thumbnail.setAttribute('aria-selected', selected ? 'true' : 'false')
            })
        }

        gallery.querySelector('.slider-prev')?.addEventListener('click', () => show(active - 1))
        gallery.querySelector('.slider-next')?.addEventListener('click', () => show(active + 1))
        thumbnails.forEach((thumbnail, index) => thumbnail.addEventListener('click', () => show(index)))
    })
})
