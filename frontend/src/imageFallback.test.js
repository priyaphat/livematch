// @vitest-environment jsdom
import { expect, test } from 'vitest'
import { installImageFallback } from './imageFallback'

test('missing images use a local placeholder and can display a new upload', () => {
  installImageFallback()
  const image = document.createElement('img')
  image.src = '/api/media/missing'
  document.body.append(image)
  image.dispatchEvent(new Event('error'))
  expect(image.src).toContain('/image-unavailable.svg')
  expect(image.dataset.imageUnavailable).toBe('true')
  // A failure of the placeholder itself must never initiate a repeated load.
  image.dispatchEvent(new Event('error'))
  expect(image.src).toContain('/image-unavailable.svg')
  image.src = '/api/media/new-upload'
  image.dispatchEvent(new Event('load'))
  expect(image.dataset.imageUnavailable).toBeUndefined()
  expect(image.src).toContain('/api/media/new-upload')
  image.remove()
})
