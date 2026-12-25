import { useRef, useState } from 'react'
import { useCustomPhotoActions, useProductActions, useProductPhotoCandidates } from '../api/hooks'
import type { ProductDto } from '../api/types'
import { formatDate } from '../lib/format'
import { Button, ErrorBanner, Loading } from './ui'

const maxImages = 30

const maxCustomPhotos = 10

/**
 * One of a product's two sets of photos, all in view without opening an editor. Together, Profile Photos
 * then Option Photos, they are the product's images on Shopify, in order.
 */
export function ProductPhotoSection({ title, hint, photos }: { title: string; hint: string; photos: { id: number; viewUrl: string }[] }) {
  return (
    <section className="mb-3">
      <h3 className="text-sm font-medium">
        {title} ({photos.length})
      </h3>
      <p className="text-xs text-stone-500">{hint}</p>
      {photos.length === 0 ? (
        <p className="mt-1 text-sm text-stone-500 italic">None yet</p>
      ) : (
        <ul className="mt-2 flex flex-wrap gap-2">
          {photos.map((photo, i) => (
            <li key={photo.id}>
              <img src={photo.viewUrl} alt={`${title}, ${i + 1} of ${photos.length}`} loading="lazy" className="size-24 rounded-lg object-cover sm:size-32" />
            </li>
          ))}
        </ul>
      )}
    </section>
  )
}

/**
 * Upload, order and delete a product's Profile Photos (customPhotos in the API: not of any one plant, e.g.
 * studio shots). Changes save at once. On Shopify they come before the Option Photos.
 */
export function CustomPhotosEditor({ orgId, product, onDone }: { orgId: number; product: ProductDto; onDone: () => void }) {
  const actions = useCustomPhotoActions(orgId, product.id)
  const fileInput = useRef<HTMLInputElement>(null)
  const photos = product.customPhotos
  const busy = actions.add.isPending || actions.reorder.isPending || actions.remove.isPending
  const room = maxCustomPhotos - photos.length

  const move = (index: number, by: -1 | 1) => {
    const ids = photos.map((photo) => photo.id)
    ;[ids[index], ids[index + by]] = [ids[index + by], ids[index]]
    actions.reorder.mutate(ids)
  }

  return (
    <div className="mb-3 space-y-3 rounded-lg border border-stone-200 p-3 dark:border-stone-800">
      <div className="flex items-start justify-between gap-2">
        <div>
          <p className="text-sm font-medium">
            Profile Photos ({photos.length} of {maxCustomPhotos})
          </p>
          <p className="text-xs text-stone-500">The first is the main picture customers see on the front page. Option Photos follow.</p>
        </div>
        <Button variant="ghost" onClick={onDone}>
          Done
        </Button>
      </div>

      {photos.length === 0 && <p className="text-sm text-stone-600 dark:text-stone-400">No Profile Photos yet.</p>}
      <ol className="flex gap-2 overflow-x-auto">
        {photos.map((photo, index) => (
          <li key={photo.id} className="w-28 shrink-0 space-y-1">
            <img src={photo.viewUrl} alt={index === 0 ? 'Main picture' : `Profile Photo ${index + 1}`} className="size-28 rounded-lg object-cover" />
            <div className="flex items-center justify-between text-xs">
              <button type="button" aria-label={`Move Profile Photo ${index + 1} earlier`} className="px-1 disabled:opacity-30" disabled={busy || index === 0} onClick={() => move(index, -1)}>
                ←
              </button>
              <button
                type="button"
                className="text-red-700 underline disabled:opacity-30 dark:text-red-400"
                disabled={busy}
                onClick={() => window.confirm('Delete this Profile Photo?') && actions.remove.mutate(photo.id)}
              >
                Delete
              </button>
              <button
                type="button"
                aria-label={`Move Profile Photo ${index + 1} later`}
                className="px-1 disabled:opacity-30"
                disabled={busy || index === photos.length - 1}
                onClick={() => move(index, 1)}
              >
                →
              </button>
            </div>
          </li>
        ))}
      </ol>

      <ErrorBanner error={actions.add.error ?? actions.reorder.error ?? actions.remove.error} />
      {/* No capture attribute: phones offer the photo library too, where edited studio shots live. */}
      <input
        ref={fileInput}
        type="file"
        accept="image/*"
        multiple
        className="hidden"
        aria-label="Choose Profile Photos"
        onChange={(e) => {
          const files = Array.from(e.target.files ?? []).slice(0, room)
          e.target.value = '' // so the same file can be chosen again
          if (files.length > 0) actions.add.mutate(files)
        }}
      />
      <Button disabled={busy || room <= 0} onClick={() => fileInput.current?.click()}>
        {actions.add.isPending ? 'Uploading…' : room <= 0 ? `At most ${maxCustomPhotos}` : 'Add photos'}
      </Button>
    </div>
  )
}

/**
 * Change a product's Option Photos (images in the API): their order, and which photos of its plants. The
 * backend keeps them filled in with each for-sale plant's latest photo. Nothing changes until Save.
 */
export function ProductImagePicker({ orgId, product, onDone }: { orgId: number; product: ProductDto; onDone: () => void }) {
  const candidates = useProductPhotoCandidates(orgId, product.id, true)
  const { setImages } = useProductActions(orgId)
  const [selected, setSelected] = useState<number[]>(() => product.images.map((image) => image.photoId))

  // Where to show each chosen photo: the current link from either list.
  const linkFor = (photoId: number) =>
    candidates.data?.find((c) => c.id === photoId)?.viewUrl ?? product.images.find((image) => image.photoId === photoId)?.viewUrl

  const move = (index: number, by: -1 | 1) =>
    setSelected((ids) => {
      const next = [...ids]
      ;[next[index], next[index + by]] = [next[index + by], next[index]]
      return next
    })

  return (
    <div className="mb-3 space-y-3 rounded-lg border border-stone-200 p-3 dark:border-stone-800">
      <div className="flex items-start justify-between gap-2">
        <div>
          <p className="text-sm font-medium">Option Photos, in order ({selected.length})</p>
          <p className="text-xs text-stone-500">
            {product.customPhotos.length > 0
              ? 'Customers see these after the Profile Photos.'
              : 'The first is the main picture customers see, until you add a Profile Photo.'}
          </p>
        </div>
        {selected.length > 0 && (
          <Button variant="danger" className="shrink-0" onClick={() => setSelected([])}>
            Remove all
          </Button>
        )}
      </div>
      {selected.length === 0 && product.images.length > 0 && (
        <p role="status" className="text-sm text-amber-800 dark:text-amber-300">
          Save to take all {product.images.length} off this product. The photos stay on their plants' pages, and a plant is added again when it gets a new photo.
        </p>
      )}
      {selected.length === 0 ? (
        <p className="text-sm text-stone-600 dark:text-stone-400">None chosen. Tap photos below to add them.</p>
      ) : (
        <ol className="flex gap-2 overflow-x-auto pb-1">
          {selected.map((photoId, index) => (
            <li key={photoId} className="w-24 shrink-0 space-y-1">
              <img src={linkFor(photoId)} alt={`Option Photo ${index + 1}`} className="size-24 rounded-lg object-cover" />
              <div className="flex justify-between">
                <button type="button" aria-label="Move earlier" disabled={index === 0} className="px-1 disabled:opacity-30" onClick={() => move(index, -1)}>
                  ←
                </button>
                <button type="button" aria-label="Remove" className="px-1 text-red-700 dark:text-red-400" onClick={() => setSelected((ids) => ids.filter((id) => id !== photoId))}>
                  ✕
                </button>
                <button
                  type="button"
                  aria-label="Move later"
                  disabled={index === selected.length - 1}
                  className="px-1 disabled:opacity-30"
                  onClick={() => move(index, 1)}
                >
                  →
                </button>
              </div>
            </li>
          ))}
        </ol>
      )}

      <div>
        <p className="text-sm font-medium">Photos of these plants</p>
        <p className="text-xs text-stone-500">Plants for sale are added for you, with their latest photo. Tap a photo to add it back or add another.</p>
      </div>
      {candidates.isPending && <Loading />}
      <ErrorBanner error={candidates.error} />
      {candidates.data?.length === 0 && <p className="text-sm text-stone-600 dark:text-stone-400">No photos of these plants yet.</p>}
      <ul className="grid grid-cols-3 gap-2 sm:grid-cols-5">
        {candidates.data?.map((photo) => {
          const isSelected = selected.includes(photo.id)
          return (
            <li key={photo.id}>
              <button
                type="button"
                disabled={isSelected || selected.length >= maxImages}
                onClick={() => setSelected((ids) => [...ids, photo.id])}
                className="block w-full text-left disabled:opacity-40"
                aria-label={`Add photo of ${photo.barcode} from ${formatDate(photo.takenAt)}`}
              >
                <img src={photo.viewUrl} alt="" loading="lazy" className="aspect-square w-full rounded-lg object-cover" />
                <span className="mt-0.5 block truncate font-mono text-[10px]">{photo.barcode}</span>
                <span className="block text-[10px] text-stone-500">{formatDate(photo.takenAt)}</span>
              </button>
            </li>
          )
        })}
      </ul>

      <ErrorBanner error={setImages.error} />
      <div className="flex gap-2">
        <Button disabled={setImages.isPending} onClick={() => setImages.mutate({ productId: product.id, photoIds: selected }, { onSuccess: onDone })}>
          {setImages.isPending ? 'Saving…' : 'Save Option Photos'}
        </Button>
        <Button variant="secondary" onClick={onDone}>
          Cancel
        </Button>
      </div>
    </div>
  )
}
