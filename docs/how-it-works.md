# How TonkaGo works

![Visitors, editors and developers use one TonkaGo server, which keeps its content in PostgreSQL and a data folder](images/how-tonkago-works.png)

TonkaGo is one program with one database. Website and Studio run in it side by
side and use the same content.

## A visitor opens a page

1. The server looks up the page or [route](routes.md) for the address.
2. If the page has a [controller](controllers.md), it loads extra data, for
   example the latest news.
3. The [template](template-helpers.md) and its [bricks](bricks.md) turn the
   content into finished HTML. Popular pages can come from the cache.

Visitors only see published content.

## An editor changes a page

The Studio is an app in the browser. It asks the server for content and sends
back the changes. The server checks the [rights](permissions.md) on every
request. A change stays a draft until someone [publishes](documents.md) it, and
earlier versions can be restored. The preview uses the same templates as the
website.

## A developer extends the site

Your project holds the templates, bricks, controllers and the list of
[bundles](bundles.md). Bundles such as Forms or Shop are Go packages. The build
puts Core, bundles and your own code into one program, so a new bundle or a new
version needs a new build. See [updating](deployment.md).

## Where the content is stored

| Place | Content |
|---|---|
| PostgreSQL | pages, [data objects](data-objects.md), versions, users and rights |
| Data folder | uploaded [files](assets.md) and the image sizes made from them |

Back up both together. A mail server, Redis as a shared cache and OpenSearch are
optional.
