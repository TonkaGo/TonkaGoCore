# How TonkaGo works

![Visitors, editors and developers use one TonkaGo server, which keeps its content in PostgreSQL and a data folder](images/how-tonkago-works.png)

TonkaGo is one program with one database. The Core, in yellow, is the CMS itself:
it delivers the website, answers the Studio and manages the content. Bundles and
your own code extend it.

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

### How bundles reach the Core

Bundles run in the same program. They call the Core directly through its public
Go interfaces, not over the web API. The Core checks rights and validates the
data as it does for a change in the Studio. Bundles do not read or write the
tables of the Core. Their own data is in their own tables.

These are rules for the code, not a barrier: a bundle can technically do
whatever the program can. Only install bundles you trust.

Other systems, for example an app, use the web API of the
[Headless](https://github.com/TonkaGo/TonkaGoHeadless) bundle.

[What is connected to what](connections.md) lists every connection with its place in
the code.

## Where the content is stored

| Place | Content |
|---|---|
| PostgreSQL | pages, [data objects](data-objects.md), versions, users and rights |
| Data folder | uploaded [files](assets.md) and the image sizes made from them |

Back up both together. A mail server, Redis as a shared cache and OpenSearch are
optional.
