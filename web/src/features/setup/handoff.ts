import type { ManifestHandoff } from './read'

/** The name of the form field GitHub reads the manifest from. */
export const MANIFEST_FIELD = 'manifest'

export type FormPost = { action: string; fields: { name: string; value: string }[] }

/** The form that carries the manifest to GitHub: one POST, one field. */
export const formPost = ({ postUrl, manifest }: ManifestHandoff): FormPost => ({
  action: postUrl,
  fields: [{ name: MANIFEST_FIELD, value: manifest }],
})

/** Builds the hidden form in the page and submits it, which leaves this page for GitHub. */
export const submitFormPost = (post: FormPost): void => {
  const form = document.createElement('form')
  form.method = 'post'
  form.action = post.action
  form.hidden = true
  for (const f of post.fields) {
    const input = document.createElement('input')
    input.type = 'hidden'
    input.name = f.name
    input.value = f.value
    form.append(input)
  }
  document.body.append(form)
  form.submit()
}

/** Sends the person to GitHub with the manifest, as GitHub's manifest flow asks. */
export const openGithubWithManifest = (handoff: ManifestHandoff): void => submitFormPost(formPost(handoff))
