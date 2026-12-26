# The operator's blog, which is built from a repository of its own and shares this
# project's registry and build account. It ships on every push to main rather than
# on a release tag, because a published post is not a release.
#
# All of it is conditional on blog_repo, so a fork that has no blog gets nothing.
# The repository must be selected in the Cloud Build GitHub App first, exactly as
# README.md describes for this one.

locals {
  blog_enabled = var.blog_repo != ""
}

# Only the container. Terraform would write the value into state, so the key itself
# is added by hand -- see README.md.
resource "google_secret_manager_secret" "blog_openrouter" {
  count = local.blog_enabled ? 1 : 0

  project   = var.project_id
  secret_id = "blog-openrouter-api-key"

  replication {
    auto {}
  }

  depends_on = [google_project_service.secret_manager]
}

resource "google_secret_manager_secret_iam_member" "build_reads_blog_openrouter" {
  count = local.blog_enabled ? 1 : 0

  project   = var.project_id
  secret_id = google_secret_manager_secret.blog_openrouter[0].secret_id
  role      = "roles/secretmanager.secretAccessor"
  member    = "serviceAccount:${google_service_account.build.email}"
}

resource "google_cloudbuild_trigger" "blog_publish" {
  count = local.blog_enabled ? 1 : 0

  project     = var.project_id
  location    = "global"
  name        = "blog-publish"
  description = "Build the blog and roll it out on every push to main."

  filename        = "cloudbuild.yaml"
  service_account = google_service_account.build.id

  github {
    owner = var.blog_owner
    name  = var.blog_repo

    push {
      branch = "^main$"
    }
  }

  # An empty _CHART_ID is what the blog's cloudbuild.yaml reads as publish only.
  substitutions = {
    _IMAGE     = "${local.image_base}/blog"
    _TAG       = "$SHORT_SHA"
    _CHART_ID  = var.blog_chart_id
    _PANEL_URL = var.panel_origin
  }

  depends_on = [
    google_project_service.cloud_build,
    google_service_account_iam_member.cloud_build_agent_can_impersonate,
    google_secret_manager_secret_iam_member.build_reads_blog_openrouter,
  ]
}
