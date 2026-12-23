import test from 'node:test'
import assert from 'node:assert/strict'
import {readFileSync,existsSync,statSync} from 'node:fs'
import {join,resolve} from 'node:path'
import {createRequire} from 'node:module'
import {pathToFileURL} from 'node:url'
import {normalize} from '../src/host/config.js'
import * as plugin from '../lib/index.js'
const root=process.env.DSH_ROOT || join(process.env.APPDATA || '/nonexistent','npm/node_modules/@deepseek-ai/dsh')
const installed=existsSync(join(root,'package.json'))
const json=file=>JSON.parse(readFileSync(file,'utf8'))
const load=name=>import(pathToFileURL(join(root,'node_modules/@deepseek-ai',name,'lib/index.js')))
test('installed DSH package readers, patch, metadata, graph and volatile schema',{skip:!installed},async()=>{
  const req=createRequire(join(root,'package.json'))
  const boot=await load('dsh-app-boot')
  await load('dsh-package-manifest')
  const manager=await load('dsh-plugin-manager')
  assert.equal(manager.parseInstallSpec(resolve('.')).kind,'path')
  const {ClientModuleRegistry}=await load('dsh-client-modules')
  const manifest=json('package.json')
  const version=json(join(root,'package.json')).version
  assert.equal(boot.evaluatePluginCompatibility(manifest,{},version),undefined)
  assert(req('semver').satisfies(version,manifest.engines.dsh))
  const [patch]=boot.bundlePatchPaths(resolve('.'),manifest.dsh.bundle)
  assert.equal(boot.loadOverlayPatches('dsh',patch)[0].insert[0].name,manifest.name)
  assert.deepEqual(req('yaml').parse(readFileSync(patch,'utf8')),[{insert:[{id:plugin.name,name:manifest.name}]}])
  const metaInfo=boot.readPluginMeta(manifest.name,pathToFileURL(resolve('lib/index.js')).href)
  assert(metaInfo?.icon && metaInfo.title && !metaInfo.error)
  assert(statSync(manifest.icon).size<4096)
  for(const lang of ['zh','en']) assert(json('locale/'+lang+'.json').meta.title)
  const registry=Object.assign(Object.create(ClientModuleRegistry.prototype),{pkgMeta:new Map(),locatePkgJson:()=>({packageName:manifest.name,path:resolve('package.json')})})
  const meta=registry.resolveMeta(manifest.name,pathToFileURL(resolve('.')).href)
  assert.equal(meta.meta.clientPath,resolve('lib/client.js'))
  for (const dep of meta.meta.inject) assert(existsSync(join(root,'node_modules',dep,'lib/client.js')))
  const z=req('@deepseek-ai/schemastery').default ?? req('@deepseek-ai/schemastery')
  const schema=new z(plugin.Config.toJSON())
  assert.equal(schema.dict.matchBaseUrl.meta.default,'http://122.247.168.188:18080/v1')
  assert.equal(schema.dict.matchBaseUrl.meta.volatile,true)
  assert.equal(schema.dict.pollIntervalSec.meta.default,60)
  const original=process.argv[1]
  try {
    process.argv[1]=join(root,'lib/bin.js')
    const native=await import('../lib/index.js?native')
    assert(boot.isNativeConfigSchema(native.Config))
    const live=native.Config['~standard'].validate({provider:'demo',pollIntervalSec:27}).value
    assert.equal(normalize(live).matchBaseUrl,'http://122.247.168.188:18080')
    assert.equal(normalize(native.Config['~standard'].validate({matchBaseUrl:''}).value).matchBaseUrl,'')
    assert.equal(normalize(live).provider,'demo')
    assert.equal(normalize(live).pollIntervalSec,27)
  } finally { process.argv[1]=original }
})
test('real Cordis mounts host, exact route uses actual DSH RPC schema',{skip:!installed},async()=>{
  const {Context}=await load('cordis')
  const {serverResponseSchema}=await load('dsh-client-connection')
  const ctx=new Context(),routes=[]
  ctx.provide('connection',{fetch:{register:route=>routes.push(route)}})
  const fiber=ctx.plugin(plugin,{})
  await new Promise(resolve=>setImmediate(resolve))
  assert.equal(routes.length,5)
  for (const route of routes) {
    const method=route.path.slice(5)
    const req=new Request('http://local'+route.path,{method:'POST',body:JSON.stringify({type:'client-request',method,rpcId:'1',payload:{}})})
    const body=await (await route.fetch(req)).json()
    assert(serverResponseSchema.safeParse(body).success)
    if(method.endsWith('/get')) assert.equal(body.result.value.status,'unconfigured')
  }
  await fiber.dispose()
})

test('actual DSH connection shares /api with gateway, teardown removes exact routes',{skip:!installed},async()=>{
  const {Context}=await load('cordis')
  const {HostConnectionService}=await load('dsh-client-connection')
  const ctx=new Context()
  const conn=new HostConnectionService(ctx,[],undefined)
  conn.rpc.intercept('/api',()=>true,async()=>({ok:true,value:'gateway'}))
  let hidden=false
  ctx.provide('settings',{configure({auto}){hidden=!auto;return ()=>{hidden=false}},
    describe(){return []}})
  const fiber=ctx.plugin(plugin,{})
  await new Promise(resolve=>setImmediate(resolve))
  assert(hidden)
  const handler=conn.createSharedFetchHandler('/api')
  async function call(method){
    const request=new Request('http://localhost/api/'+method,{method:'POST',headers:{'content-type':'application/json'},
      body:JSON.stringify({type:'client-request',rpcId:'request-1',method,payload:{}})})
    const response=await handler.fetch(request)
    return (await response.json()).result.value
  }
  assert.equal((await call('llm-gateway-budget/get')).status,'unconfigured')
  assert.equal(await call('other/query'),'gateway')
  await fiber.dispose()
  assert.equal(await call('llm-gateway-budget/get'),'gateway')
  assert.equal(hidden,false)
  await conn.operator.dispose()
})
