import { installNative } from "./native";
import { expect, test } from "@playwright/test";

for(const mode of ["tcp_https","h3"] as const)test(`HTTP batches continue until the download target in ${mode}`,async({page},testInfo)=>{
  await page.goto("/");
  await expect(page.getByRole("heading",{name:"测速工作台"})).toBeVisible();
  if(mode==="h3")await page.getByRole("tab",{name:"H3",exact:true}).click();
  await page.getByRole("button",{name:"设置",exact:true}).click();
  await page.locator(".settings-advanced > summary").click();
  await page.getByLabel("HTTP 候选批量",{exact:true}).fill("2");
  await page.getByLabel("新节点达标目标",{exact:true}).fill("6");
  await page.getByLabel("最终结果数",{exact:true}).fill("3");
  await page.getByRole("button",{name:"保存设置",exact:true}).click();
  await expect(page.getByText("设置已保存",{exact:true})).toBeVisible();
  await page.getByRole("button",{name:"测速工作台",exact:true}).click();
  await page.getByRole("button",{name:"开始测速",exact:true}).click();
  await page.locator(".run-details > summary").click();
  const queue=page.getByLabel("带宽新节点队列");
  await expect(page.locator(".status-pill")).toHaveCount(3);
  await page.locator(".run-details > summary").click();
  await expect(queue).toContainText("新节点通过：6 / 6",{timeout:10000});
  expect(Number((await queue.locator("span").first().innerText()).split("：")[1])).toBeGreaterThan(2);
  await expect(page.getByText("本轮候选已测完，未达到目标",{exact:true})).toHaveCount(0);
  await page.screenshot({path:testInfo.outputPath("http-batch-refill.png")});
  expect(await page.evaluate(()=>document.documentElement.scrollWidth-document.documentElement.clientWidth)).toBe(0);
});

for(const mode of ["tcp_https","h3"] as const)test(`pins survive the next run outside the result quota in ${mode}`,async({page},testInfo)=>{
  await page.goto("/");
  await expect(page.getByRole("heading",{name:"测速工作台"})).toBeVisible();
  if(mode==="h3")await page.getByRole("tab",{name:"H3",exact:true}).click();
  await page.getByRole("button",{name:"开始测速",exact:true}).click();
  const pin=page.getByRole("button",{name:/^固化 /}).first();
  await expect(pin).toBeVisible({timeout:8000});
  await expect(pin).toHaveAttribute("aria-pressed","false");
  await expect(page.getByRole("columnheader",{name:"固化",exact:true})).toHaveCount(0);
  await pin.hover();
  await expect(page.getByRole("tooltip")).toContainText("后续测速失败也保留");
  const label=(await pin.getAttribute("aria-label"))!;
  const key=label.slice("固化 ".length);
  await expect(page.getByRole("rowheader").filter({has:page.getByRole("button",{name:label,exact:true})})).toHaveCount(1);
  await pin.click();
  const unpin=page.getByRole("button",{name:`取消固化 ${key}`,exact:true});
  await expect(unpin).toBeVisible();
  await expect(unpin).toHaveAttribute("aria-pressed","true");
  await expect(page.getByRole("dialog")).toHaveCount(0);
  await expect(page.locator(".results-toolbar .results-summary")).toHaveText("15 个节点");
  await page.getByRole("button",{name:"开始测速",exact:true}).click();
  await expect(unpin).toBeDisabled();
  await expect(page.getByRole("button",{name:"开始测速",exact:true})).toBeVisible({timeout:8000});
  const row=page.getByRole("row").filter({has:unpin});
  await expect(row).toContainText("固化保留 · 通过");
  await expect(page.locator(".status-pill")).toHaveCount(16);
  await expect(unpin).toBeEnabled();
  await unpin.hover();
  await expect(page.getByRole("tooltip")).toContainText("已固化保留，点击取消");
  await page.locator(".results-panel .section-heading h2").hover();
  await expect(page.getByRole("tooltip")).toHaveCount(0);
  await page.screenshot({path:testInfo.outputPath("pinned-results.png")});
  expect(await page.evaluate(()=>document.documentElement.scrollWidth-document.documentElement.clientWidth)).toBe(0);
  await unpin.focus();
  await unpin.press("Space");
  await expect(page.getByRole("button",{name:label,exact:true})).toBeVisible();
  await expect(page.getByRole("button",{name:label,exact:true})).toHaveAttribute("aria-pressed","false");
  await expect(page.getByRole("dialog")).toHaveCount(0);
});

for(const mode of ["tcp_https","h3"] as const)test(`HTTP selection and download queues remain clear in ${mode}`,async({page},testInfo)=>{
  await installNative(page);
  await page.goto("/");
  await expect(page.getByRole("heading",{name:"测速工作台"})).toBeVisible();
  await page.evaluate(mode=>{
    window.__emitNative("run:progress",{runId:"queue",mode,state:"running",startedAt:new Date().toISOString(),stages:[
      {name:mode==="h3"?"http3":"https",input:500,passed:350,failed:150,selected:200,durationMs:5000,state:"completed"},
      {name:"bandwidth",input:33,passed:18,failed:12,attemptsCompleted:30,attemptsTotal:33,durationMs:10000,state:"running",queue:{pool:200,target:30,planned:50,active:3,pending:17,passed:18}},
    ],failures:{}});
  },mode);
  await page.locator(".run-details > summary").click();
  const queue=page.getByLabel("带宽新节点队列");
  await expect(queue).toContainText("新节点候选池：200累计安排：50待测：17在测：3新节点通过：18 / 30");
  await expect(page.getByRole("progressbar",{name:"带宽进度"})).toHaveAttribute("aria-valuenow","60");
  await expect(page.getByLabel("候选路径")).toContainText(`200${mode==="h3"?"新节点入选":"HTTPS 入选"}`);
  await expect(page.getByText("本阶段预计剩余",{exact:true})).toHaveCount(0);
  const columns=await page.locator(".active-stage-metrics").evaluate((element)=>getComputedStyle(element).gridTemplateColumns.split(" "));
  expect(columns).toHaveLength(3);
  await page.screenshot({path:testInfo.outputPath("download-queue.png")});
  expect(await page.evaluate(()=>document.documentElement.scrollWidth-document.documentElement.clientWidth)).toBe(0);
});

test("early failed probes show skipped work without inflating executed attempts",async({page},testInfo)=>{
  await installNative(page);
  await page.goto("/");
  await expect(page.getByRole("heading",{name:"测速工作台"})).toBeVisible();
  await page.getByRole("tab",{name:"H3",exact:true}).click();
  await expect(page.getByRole("tab",{name:"H3",exact:true})).toHaveAttribute("aria-selected","true");
  const update=async(completed:number,state:"running"|"completed")=>page.evaluate(({completed,state})=>{
    window.__emitNative("run:progress",{runId:"early-stop",mode:"h3",state,startedAt:new Date().toISOString(),stages:[{name:"quic",input:3,passed:0,failed:completed,attemptsCompleted:completed,attemptsSkipped:completed*2,attemptsTotal:9,durationMs:2000,state}],failures:{quic_timeout:completed}});
  },{completed,state});
  await update(2,"running");
  await expect(page.getByLabel("当前测速进度")).toContainText("2 / 9 次探测 · 提前跳过 4 次");
  await expect(page.getByText("1 次/秒",{exact:true})).toBeVisible();
  await expect(page.getByText("1 秒",{exact:true})).toBeVisible();
  await page.locator(".run-details > summary").click();
  const stage=page.locator(".stage").filter({hasText:"QUIC"});
  await expect(stage).toContainText("提前跳过 4 次");
  await page.screenshot({path:testInfo.outputPath("early-stop-progress.png")});
  await update(3,"completed");
  await page.evaluate(()=>{
    const now=new Date().toISOString();
    window.__emitNative("run:complete",{runId:"early-stop",mode:"h3",state:"completed",startedAt:now,finishedAt:now,results:[],stages:[{name:"quic",input:3,passed:0,failed:3,attemptsCompleted:3,attemptsSkipped:6,attemptsTotal:9,durationMs:2000,state:"completed"}]});
  });
  await expect(page.getByRole("progressbar",{name:"QUIC进度"})).toHaveCount(0);
  await expect(stage).toContainText("0 通过 · 3 失败");
  await expect(stage).toContainText("提前跳过 6 次");
  expect(await page.evaluate(()=>document.documentElement.scrollWidth-document.documentElement.clientWidth)).toBe(0);
});

test("workspace remains stable through a complete run",async({page},testInfo)=>{
  await page.addInitScript(()=>{
    Object.defineProperty(navigator,"clipboard",{configurable:true,value:{writeText:async(value:string)=>{(window as typeof window&{__copiedText?:string}).__copiedText=value;}}});
  });
  await page.goto("/");
  await expect(page.getByRole("heading",{name:"测速工作台"})).toBeVisible();
  const stage=page.getByLabel("测速阶段");
  await expect(stage).toHaveCount(0);
  await page.getByRole("button",{name:/开始测速/}).click();
  await expect(page.getByRole("button",{name:/取消测速/})).toBeVisible();
  await expect(page.getByLabel("当前测速进度")).toContainText("进行中");
  await expect(page.getByRole("progressbar")).toBeVisible();
  await page.locator(".run-details > summary").click();
  await expect(page.getByLabel("候选路径")).toBeVisible();
  await expect(page.locator(".stage").filter({hasText:"保留复检"})).toBeVisible();
  await expect(stage.locator(".stage")).toHaveCount(7);
  await expect(page.getByText("104.18.1.20:8443")).toBeVisible({timeout:8000});
  const search=page.getByRole("textbox",{name:"筛选节点"});
  for(const query of ["JP","日本"]){
    await search.fill(query);
    const rows=page.getByLabel("Cloudflare 节点测速结果").getByRole("row");
    await expect(rows.nth(1)).toContainText("🇯🇵日本");
    await expect(page.getByText("104.18.1.20:8443",{exact:true})).toHaveCount(0);
  }
  await search.fill("");
  const retention=page.getByRole("switch",{name:"上轮节点复测"});
  const retentionControl=page.locator(".retention-switch [data-slot='switch-content']");
  await expect(retention).toBeChecked();
  await retentionControl.click();
  await expect(retention).not.toBeChecked();
  await retentionControl.click();
  await expect(retention).toBeChecked();
  await page.getByText("104.18.1.20:8443").click();
  await expect(page.locator('[data-slot="drawer-content"]')).toBeVisible();
  await expect(page.locator('[data-slot="drawer-content"]')).toContainText("🇨🇳中国");
  await page.waitForTimeout(350);
  expect(await page.locator(".drawer__dialog").evaluate(element=>element.getBoundingClientRect().width)).toBeGreaterThan(350);
  await page.screenshot({path:testInfo.outputPath("drawer.png"),fullPage:true});
  await page.getByRole("button",{name:"关闭"}).click();
  await expect(page.locator('[data-slot="drawer-content"]')).not.toBeVisible();
  await page.getByLabel("复制选项").click();
  await expect(page.getByRole("checkbox",{name:"地区标签"})).toBeChecked();
  await expect(page.getByRole("checkbox",{name:"HTTP 平均延迟"})).toBeChecked();
  await expect(page.getByRole("checkbox",{name:"下载带宽"})).toBeChecked();
  await page.locator('[data-slot="checkbox-content"]').filter({hasText:"TCP P95"}).click();
  await page.getByRole("button",{name:/^复制全部 \d+ 个$/}).click();
  expect(await page.evaluate(()=>(window as typeof window&{__copiedText?:string}).__copiedText?.split("\n")[0])).toBe("104.18.1.20:8443#🇨🇳中国|TCP22ms|HTTP44ms|186Mbps");
  await page.screenshot({path:testInfo.outputPath("workspace.png"),fullPage:true});
  const overflow=await page.evaluate(()=>({x:document.documentElement.scrollWidth-document.documentElement.clientWidth,y:document.documentElement.scrollHeight-document.documentElement.clientHeight}));
  expect(overflow.x).toBe(0); expect(overflow.y).toBe(0);
});

test("progress stays responsive while previous results remain visible",async({page},testInfo)=>{
  await page.goto("/");
  await page.getByRole("button",{name:/开始测速/}).click();
  await expect(page.getByText("104.18.1.20:8443")).toBeVisible({timeout:8000});

  await page.getByRole("button",{name:/开始测速/}).click();
  await expect(page.getByRole("button",{name:/取消测速/})).toBeVisible();
  await page.locator(".run-details > summary").click();
  const tcpStage=page.locator(".stage").filter({hasText:"TCP"});
  await expect(tcpStage.locator(".stage-time")).toContainText("探测",{timeout:4000});
  await page.screenshot({path:testInfo.outputPath("progress.png"),fullPage:true});

  const content=page.locator(".main-content");
  await content.evaluate(element=>{element.scrollTop=element.scrollHeight;});
  expect(await content.evaluate(element=>element.scrollTop)).toBeGreaterThan(0);
  await page.waitForTimeout(700);
  await content.evaluate(element=>{element.scrollTop=0;});
  expect(await content.evaluate(element=>element.scrollTop)).toBe(0);
  await expect(page.getByRole("button",{name:/开始测速/})).toBeVisible({timeout:8000});
  await page.locator(".run-details > summary").click();
  const retainedStage=page.locator(".stage").filter({hasText:"保留复检"});
  await expect(retainedStage).toContainText("14 通过 · 1 失败");
  await expect(page.getByLabel("候选路径")).toContainText("15复检输入");
});

test("stage checkpoints restart HTTPS bandwidth and ranking",async({page},testInfo)=>{
  await page.goto("/");
  const start=page.getByRole("button",{name:/开始测速/});
  await start.click();
  await expect(start).toBeVisible({timeout:8000});

  const restart=async(name:string,runningIndex:number,reusedIndexes:number[])=>{
    await page.getByRole("button",{name:"阶段重测"}).click();
    const option=page.getByRole("menuitem",{name:new RegExp(name)});
    await expect(option).toContainText("个输入");
    await option.click();
    await expect(page.getByRole("button",{name:/取消测速/})).toBeVisible();
    const stages=page.locator(".stage");
    for(const index of reusedIndexes)await expect(stages.nth(index)).toHaveAttribute("data-state","reused",{timeout:3000});
    await expect(stages.nth(runningIndex)).toHaveAttribute("data-state","running",{timeout:3000});
    await expect(start).toBeVisible({timeout:8000});
    await page.waitForTimeout(80);
  };

  await restart("从 HTTPS 开始",3,[0,1,2]);
  await restart("仅重测带宽",5,[0,1,2,3,4]);
  await restart("仅重新排序",6,[0,1,2,3,4,5]);
  await page.getByRole("button",{name:"阶段重测"}).click();
  await page.waitForTimeout(350);
  await page.screenshot({path:testInfo.outputPath("stage-restart-menu.png"),fullPage:true});
});

test("settings and sources fit without overlap",async({page},testInfo)=>{
  await page.goto("/");
  await page.getByRole("button",{name:"设置"}).click();
  await expect(page.getByRole("heading",{name:"测速设置"})).toBeVisible();
  await expect(page.getByLabel("下载测速 URL",{exact:true})).toHaveValue("https://speed.cloudflare.com/__down?bytes=99999999");
  await page.getByRole("button",{name:/常用地址/}).click();
  await page.getByRole("option",{name:/OpenBSD 7\.9.*195 MiB/}).click();
  await expect(page.getByLabel("下载测速 URL",{exact:true})).toHaveValue("https://cloudflare.cdn.openbsd.org/pub/OpenBSD/7.9/src.tar.gz");
  await page.getByLabel("下载测速 URL",{exact:true}).fill("https://downloads.example.test/custom.bin");
  await expect(page.getByRole("button",{name:/常用地址/})).toContainText("自定义地址");
  const saveSettings=page.getByRole("button",{name:/保存设置/});
  const saveTop=(await saveSettings.boundingBox())!.y;
  await page.getByLabel("允许国家选择器").click();
  await page.getByRole("searchbox",{name:"搜索允许国家"}).fill("中国");
  await page.getByRole("option",{name:/中国.*CN/}).click();
  await expect(page.getByLabel("允许国家已选")).toContainText("CN");
  const countryFlag=page.getByLabel("允许国家已选").locator(".country-flag").first();
  await expect(countryFlag).toBeVisible();
  await expect(countryFlag).toHaveText("🇨🇳");
  await expect(page.getByRole("searchbox",{name:"搜索允许国家"})).not.toBeVisible();
  await page.getByLabel("排除国家选择器").click();
  await page.getByRole("searchbox",{name:"搜索排除国家"}).fill("CN");
  await page.getByRole("option",{name:/中国.*CN/}).click();
  await expect(page.getByRole("searchbox",{name:"搜索排除国家"})).not.toBeVisible();
  await page.screenshot({path:testInfo.outputPath("settings.png"),fullPage:true});
  const settingsClipped=await page.locator("button, input").evaluateAll(nodes=>nodes
    .filter(node=>node.scrollWidth>node.clientWidth+1||node.scrollHeight>node.clientHeight+1)
    .map(node=>({label:node.getAttribute("aria-label")??node.textContent,width:node.clientWidth,scrollWidth:node.scrollWidth,height:node.clientHeight,scrollHeight:node.scrollHeight})));
  expect(settingsClipped).toEqual([]);
  await page.locator(".main-content").evaluate(element=>{element.scrollTop=element.scrollHeight;});
  await expect(saveSettings).toBeVisible();
  expect(Math.abs((await saveSettings.boundingBox())!.y-saveTop)).toBeLessThanOrEqual(1);
  await saveSettings.click();
  const countryError=page.locator(".page-action-status");
  await expect(countryError).toHaveText("国家 CN 不能同时出现在允许和排除列表");
  await page.locator(".main-content").evaluate(element=>{element.scrollTop=element.scrollHeight;});
  await expect(countryError).toBeVisible();
  await page.screenshot({path:testInfo.outputPath("settings-bottom.png"),fullPage:true});
  await page.getByRole("button",{name:"数据源"}).click();
  await expect(page.getByRole("heading",{name:"数据源管理"})).toBeVisible();
  await page.screenshot({path:testInfo.outputPath("sources.png"),fullPage:true});
  const clipped=await page.locator("button, input").evaluateAll(nodes=>nodes.filter(node=>node.scrollWidth>node.clientWidth+1||node.scrollHeight>node.clientHeight+1).length);
  expect(clipped).toBe(0);
});

test("source enable switches update the active count",async({page})=>{
  await page.goto("/");
  await page.getByRole("button",{name:"数据源"}).click();
  const firstSource=page.getByRole("switch",{name:"社区示例源 A 启用状态"});
  const secondSource=page.getByRole("switch",{name:"社区示例源 B 启用状态"});
  const switches=page.locator('[data-slot="switch-content"]');
  await expect(firstSource).toBeChecked();
  await expect(secondSource).not.toBeChecked();
  await switches.nth(0).click();
  await expect(firstSource).not.toBeChecked();
  await expect(page.locator(".section-heading span")).toHaveText("0 / 2 已启用");
  await switches.nth(1).click();
  await expect(secondSource).toBeChecked();
  await expect(page.locator(".section-heading span")).toHaveText("1 / 2 已启用");
});

test("publish settings switch modes without overlap",async({page},testInfo)=>{
  await page.goto("/");
  await page.getByRole("button",{name:"发布"}).click();
  await expect(page.getByRole("heading",{name:"结果发布"})).toBeVisible();
  await expect(page.getByText("自动发布尚未生效")).toBeVisible();
  await expect(page.getByRole("heading",{name:"最近可发布结果"})).toBeVisible();
  for(const target of ["Cloudflare DNS","GitHub 仓库","GitHub Gist","Telegram Bot"]){
    await page.locator(".target-settings > summary").filter({hasText:"配置 "+target}).click();
  }
  const savePublish=page.getByRole("button",{name:/保存设置/});
  const savePublishTop=(await savePublish.boundingBox())!.y;
  await expect(page.getByRole("switch",{name:"启用 GitHub 仓库"})).toBeVisible();
  await expect(page.getByRole("switch",{name:"启用 GitHub Gist"})).toBeVisible();
  await expect(page.getByText(/Secret Gist 只是未公开列出/)).toBeVisible();
  const inspectSetupGuide=async(buttonName:string,heading:string,closeName:string,permission:string,screenshot:string)=>{
    await page.getByRole("button",{name:buttonName}).click();
    const dialog=page.getByRole("dialog");
    await expect(dialog.getByRole("heading",{name:heading})).toBeVisible();
    await expect(dialog).toContainText(permission);
    const dialogBox=await dialog.boundingBox();
    expect(dialogBox?.width).toBeLessThanOrEqual(testInfo.project.use.viewport!.width);
    expect(dialogBox?.height).toBeLessThanOrEqual(testInfo.project.use.viewport!.height);
    await page.waitForTimeout(350);
    await page.screenshot({path:testInfo.outputPath(screenshot)});
    await dialog.getByRole("button",{name:closeName}).click();
    await expect(dialog).not.toBeVisible();
  };
  await inspectSetupGuide("Cloudflare 配置引导","配置 Cloudflare DNS","关闭 Cloudflare 配置引导","Edit zone DNS","cloudflare-guide.png");
  await inspectSetupGuide("GitHub 仓库配置引导","配置 GitHub 仓库","关闭 GitHub 仓库配置引导","Read and write","github-repository-guide.png");
  await inspectSetupGuide("Gist 配置引导","配置 GitHub Gist","关闭 Gist 配置引导","Read and write","gist-guide.png");
  await expect(page.getByText("启用 Cloudflare 代理")).toBeVisible();
  await page.getByRole("tab",{name:"TXT 记录"}).click();
  await expect(page.getByText("启用 Cloudflare 代理")).not.toBeVisible();
  const outputPreview=page.getByLabel("发布内容预览");
  await expect(outputPreview).toHaveText("104.18.1.20:443#🇺🇸美国|44ms|186M");
  const presets=page.getByRole("group",{name:"发布格式预设"});
  await presets.getByRole("button",{name:"极简",exact:true}).click();
  await expect(outputPreview).toHaveText("104.18.1.20:443#🇺🇸美国");
  await presets.getByRole("button",{name:"详细",exact:true}).click();
  await expect(outputPreview).toHaveText("104.18.1.20:443#🇺🇸美国|TCP22ms|HTTP44ms|186Mbps");
  await presets.getByRole("button",{name:"简洁（推荐）"}).click();
  const publishModes=page.getByRole("tablist",{name:"发布目标模式"});
  await publishModes.getByRole("tab",{name:"H3",exact:true}).click();
  await expect(outputPreview).toHaveText("104.18.1.20:443#🇺🇸美国|H3|44ms|186M");
  await publishModes.getByRole("tab",{name:"普通（TCP/HTTPS）"}).click();
  await page.locator(".main-content").evaluate(element=>{element.scrollTop=0;});
  await page.screenshot({path:testInfo.outputPath("publish-top.png"),fullPage:true});
  await page.getByRole("tab",{name:"汇总与节点列表"}).click();
  await page.getByRole("tab",{name:"专属中继"}).click();
  await expect(page.getByLabel("中继 URL")).toBeVisible();
  await expect(page.getByRole("textbox",{name:"中继访问密钥",exact:true})).toBeVisible();
  await expect(page.getByText(/只使用部署在自己账户下的专属中继/)).toBeVisible();
  await page.getByRole("button",{name:"部署 Worker"}).click();
  const guide=page.getByRole("dialog");
  await expect(guide.getByRole("heading",{name:"部署 Telegram 专属中继"})).toBeVisible();
  await expect(guide.getByLabel("worker.js 代码")).toContainText("ALLOWED_METHODS");
  const guideBox=await guide.boundingBox();
  expect(guideBox?.width).toBeLessThanOrEqual(testInfo.project.use.viewport!.width);
  expect(guideBox?.height).toBeLessThanOrEqual(testInfo.project.use.viewport!.height);
  await page.waitForTimeout(350);
  await page.screenshot({path:testInfo.outputPath("worker-guide.png")});
  await guide.getByRole("button",{name:"关闭部署引导"}).click();
  await expect(guide).not.toBeVisible();
  await page.locator(".main-content").evaluate(element=>{element.scrollTop=element.scrollHeight;});
  expect(Math.abs((await savePublish.boundingBox())!.y-savePublishTop)).toBeLessThanOrEqual(1);
  await expect(page.getByRole("button",{name:/测试连接/}).last()).toBeVisible();
  await page.screenshot({path:testInfo.outputPath("publish.png"),fullPage:true});
  const clipped=await page.locator("button, input, code").evaluateAll(nodes=>nodes.filter(node=>node.scrollWidth>node.clientWidth+1||node.scrollHeight>node.clientHeight+1).length);
  expect(clipped).toBe(0);
  const overlaps=await page.evaluate(()=>{
    const visible=[...document.querySelectorAll(".publish-section button, .publish-section input")].filter(element=>{const rect=element.getBoundingClientRect();return rect.width>0&&rect.height>0;});
    return visible.some((element,index)=>visible.slice(index+1).some(other=>{const a=element.getBoundingClientRect(),b=other.getBoundingClientRect();return a.left<b.right&&a.right>b.left&&a.top<b.bottom&&a.bottom>b.top;}));
  });
  expect(overlaps).toBe(false);
});

test("blocked countries change filter totals and results",async({page})=>{
  await page.goto("/");
  await page.getByRole("button",{name:"设置"}).click();
  await page.getByLabel("排除国家选择器").click();
  await page.getByRole("searchbox",{name:"搜索排除国家"}).fill("CN");
  await page.getByRole("option",{name:/中国.*CN/}).click();
  await page.locator(".main-content").evaluate(element=>{element.scrollTop=element.scrollHeight;});
  await page.getByRole("button",{name:/保存设置/}).click();
  await page.getByRole("button",{name:"测速工作台"}).click();
  await page.getByRole("button",{name:/开始测速/}).click();
  const filterStage=page.locator(".stage").filter({hasText:"解析 / 过滤"});
  await expect(filterStage).toHaveAttribute("data-state","completed",{timeout:8000});
  await expect(filterStage.locator(".stage-copy small")).toHaveText("40 通过 · 10 失败");
  await expect(page.getByText("104.18.1.21:443")).toBeVisible({timeout:8000});
  await expect(page.locator(".table__cell").filter({hasText:/^CN$/})).toHaveCount(0);
});

test("H3 requirement shares configuration and history while keeping actual protocol metrics",async({page},testInfo)=>{
  test.setTimeout(60000);
  await page.addInitScript(()=>Object.defineProperty(navigator,"clipboard",{configurable:true,value:{writeText:async(value:string)=>{(window as typeof window&{__copiedText?:string}).__copiedText=value;}}}));
  await page.goto("/");
  const toggle=page.getByRole("tab",{name:"H3",exact:true});
  await expect(toggle).toHaveAttribute("aria-selected","false");
  await page.getByRole("button",{name:/开始测速/}).click();
  await expect(page.getByText("104.18.1.20:8443",{exact:true})).toBeVisible({timeout:10000});
  const tcpRunId=await page.getByRole("combobox",{name:"查看历史运行"}).inputValue();
  await page.getByRole("button",{name:"发布",exact:true}).click();
  await page.locator(".target-settings > summary").filter({hasText:"配置 Cloudflare DNS"}).click();
  await page.getByRole("tab",{name:"TXT 记录"}).click();
  await page.getByRole("button",{name:/保存设置/}).click();
  await page.getByRole("button",{name:/测速工作台/}).click();
  await toggle.click();await expect(toggle).toHaveAttribute("aria-selected","true");
  await expect(page.getByRole("columnheader",{name:"HTTP 延迟"})).toBeVisible();
  await page.getByRole("button",{name:"设置",exact:true}).click();
  await page.locator(".settings-advanced > summary").click();
  await expect(page.getByLabel("连接并发",{exact:true})).toHaveValue("64");
  await expect(page.getByLabel("下载测速 URL",{exact:true})).toHaveValue("https://speed.cloudflare.com/__down?bytes=99999999");
  await page.getByText("H3 高级设置",{exact:true}).click();
  await expect(page.getByLabel("验证域名",{exact:true})).toHaveValue("");
  await expect(page.getByLabel("验证域名",{exact:true})).toHaveAttribute("placeholder","h3.speed.cloudflare.com");
  await expect(page.getByLabel("H3 下载测速 URL",{exact:true})).toHaveValue("https://h3.speed.cloudflare.com/__down?bytes=99999999");
  await page.getByLabel("验证域名",{exact:true}).fill("");
  await page.getByRole("button",{name:/保存设置/}).click();
  await page.screenshot({path:testInfo.outputPath("unified-settings.png")});
  await page.getByRole("button",{name:/测速工作台/}).click();await expect(toggle).toHaveAttribute("aria-selected","true");
  await page.getByRole("button",{name:/开始测速/}).click();await expect(toggle).toBeDisabled();
  await page.locator(".run-details > summary").click();
  await expect(page.getByLabel("H3 检测数量")).toContainText("累计下载：0.0 MiB");
  await expect(page.getByText("edge.example.com:443",{exact:true})).toBeVisible({timeout:10000});await expect(toggle).toBeEnabled();
  await expect(page.getByRole("columnheader",{name:"HTTP/3 延迟"})).toBeVisible();
  await expect(page.getByText(/H3 入口测量结果 · IPv4 · h3.speed.cloudflare.com/)).toBeVisible();
  await page.getByRole("button",{name:/^复制全部 \d+ 个$/}).click();
  const copied=await page.evaluate(()=>(window as typeof window&{__copiedText?:string}).__copiedText);
  expect(copied).toContain("edge.example.com:443#🇯🇵日本|H3");expect(copied).not.toContain("TCP");
  await page.getByText("edge.example.com:443",{exact:true}).click();
  await expect(page.getByLabel("逐 IP 检测明细")).toContainText("192.0.2.10");await expect(page.getByLabel("逐 IP 检测明细")).toContainText("192.0.2.11");
  await page.waitForTimeout(350);await page.screenshot({path:testInfo.outputPath("h3-domain-details.png")});await page.getByRole("button",{name:"关闭",exact:true}).click();
  for(const [label,index] of [["从 QUIC 开始",3],["从 HTTP/3 开始",4],["仅重测带宽",5],["仅重新排序",6]] as const){
    await page.getByRole("button",{name:"阶段重测"}).click();await page.getByRole("menuitem",{name:new RegExp(label)}).click();
    await expect(page.locator(".stage").nth(index)).toHaveAttribute("data-state","running");
    await expect(page.getByRole("button",{name:/开始测速/})).toBeVisible({timeout:10000});
  }
  await page.getByRole("tab",{name:"普通（TCP/HTTPS）",exact:true}).click();await expect(toggle).toHaveAttribute("aria-selected","false");
  await expect(page.getByRole("columnheader",{name:"HTTP/3 延迟"})).toBeVisible();
  await page.getByRole("combobox",{name:"查看历史运行"}).selectOption(tcpRunId);
  await expect(page.getByRole("columnheader",{name:"HTTP 延迟"})).toBeVisible();
  const history=page.getByRole("combobox",{name:"查看历史运行"});await expect(history).toContainText("H3");await expect(history).toContainText("TCP/HTTPS");
  await page.getByRole("button",{name:"发布",exact:true}).click();await page.locator(".target-settings > summary").filter({hasText:"配置 Cloudflare DNS"}).click();await expect(page.getByRole("tab",{name:"TXT 记录"})).toHaveAttribute("aria-selected","true");
});

test("publication mode tabs keep targets separate and route historical results",async({page},testInfo)=>{
  test.setTimeout(60000);
  await page.goto("/");
  await page.getByRole("button",{name:"发布",exact:true}).click();
  const save=page.getByRole("button",{name:"保存设置",exact:true});
  const publishMode=page.getByRole("tablist",{name:"发布目标模式"});
  const selectTargetMode=async(name:string)=>publishMode.getByRole("tab",{name,exact:true}).click();
  const openTargets=async()=>{
    for(const target of ["Cloudflare DNS","GitHub 仓库","GitHub Gist"]){
      await page.locator(".target-settings > summary").filter({hasText:"配置 "+target}).click();
    }
  };
  await openTargets();
  await page.getByLabel("记录名",{exact:true}).fill("cf.example.com");
  await page.getByLabel("文件路径",{exact:true}).fill("ip.txt");
  await page.getByLabel("Gist ID",{exact:true}).fill("abc123");
  await page.getByLabel("文件名",{exact:true}).fill("ip.txt");
  await page.getByLabel("Gist Personal Access Token",{exact:true}).fill("mock-shared-token");
  const gistCard=page.locator(".target-section").filter({has:page.getByRole("heading",{name:"GitHub Gist",exact:true})});
  await gistCard.locator(".publish-heading [data-slot='switch-content']").click();
  await selectTargetMode("H3");
  await expect(page.getByLabel("记录名",{exact:true})).toHaveValue("");
  await expect(page.getByLabel("文件路径",{exact:true})).toHaveValue("");
  await expect(page.getByLabel("Gist ID",{exact:true})).toHaveValue("");
  await expect(page.getByRole("tab",{name:"TXT 记录",exact:true})).toHaveAttribute("aria-selected","true");
  await page.getByLabel("记录名",{exact:true}).fill("CF.EXAMPLE.COM.");
  await save.click();await expect(page.locator(".page-action-status")).toContainText("必须与普通目标不同");
  await page.getByLabel("记录名",{exact:true}).fill("h3.example.com");
  await page.getByLabel("文件路径",{exact:true}).fill("ip.txt");
  await save.click();await expect(page.locator(".page-action-status")).toContainText("H3 GitHub 文件路径必须与普通目标不同");
  await page.getByLabel("文件路径",{exact:true}).fill("results/h3.txt");
  await page.getByLabel("Gist ID",{exact:true}).fill("ABC123");
  await page.getByLabel("文件名",{exact:true}).fill("ip.txt");
  await save.click();await expect(page.locator(".page-action-status")).toContainText("不同的 Gist ID 或文件名");
  await page.getByLabel("Gist ID",{exact:true}).fill("def456");
  await page.getByLabel("文件名",{exact:true}).fill("h3.txt");
  await expect(gistCard.locator('input[type="password"]')).toHaveCount(1);
  await save.click();await expect(page.locator(".page-action-status")).not.toHaveAttribute("role","alert");
  await expect(page.getByLabel("Gist Personal Access Token",{exact:true})).toHaveAttribute("placeholder","已配置；留空则保留");
  await gistCard.getByRole("button",{name:"测试连接",exact:true}).click();
  await expect(page.locator(".page-action-status")).not.toHaveAttribute("role","alert");
  await page.screenshot({path:testInfo.outputPath("h3-publish-targets.png"),fullPage:true});
  await page.locator(".main-content").evaluate(element=>{element.scrollTop=0;});
  await page.screenshot({path:testInfo.outputPath("publish-mode-tabs.png"),fullPage:true});
  const clipped=await page.locator(".protocol-tabs button,.target-section input,.target-actions button").evaluateAll(nodes=>nodes.filter(node=>node.scrollWidth>node.clientWidth+1||node.scrollHeight>node.clientHeight+1).length);
  expect(clipped).toBe(0);
  await selectTargetMode("普通（TCP/HTTPS）");await expect(page.getByLabel("Gist ID",{exact:true})).toHaveValue("abc123");
  await selectTargetMode("H3");await expect(page.getByLabel("Gist ID",{exact:true})).toHaveValue("def456");

  await page.getByRole("button",{name:"测速工作台",exact:true}).click();
  await expect(page.getByRole("tab",{name:"普通（TCP/HTTPS）",exact:true})).toHaveAttribute("aria-selected","true");
  const start=page.getByRole("button",{name:/开始测速/});
  const history=page.getByRole("combobox",{name:"查看历史运行"});
  const raw=page.getByRole("link",{name:"打开 Gist Raw 文件"});
  await start.click();await expect(raw).toHaveAttribute("href","https://gist.githubusercontent.com/example/abc123/raw/ip.txt",{timeout:10000});
  const tcpRunId=await history.inputValue();
  await page.getByRole("tab",{name:"H3",exact:true}).click();await start.click();
  await expect(raw).toHaveAttribute("href","https://gist.githubusercontent.com/example/def456/raw/h3.txt",{timeout:10000});
  const h3RunId=await history.inputValue();
  await page.getByRole("tab",{name:"普通（TCP/HTTPS）",exact:true}).click();
  const retry=page.getByRole("button",{name:"重试 gist",exact:true});
  await retry.click();await expect(raw).toHaveAttribute("href","https://gist.githubusercontent.com/example/def456/raw/h3.txt");
  await history.selectOption(tcpRunId);await retry.click();await expect(raw).toHaveAttribute("href","https://gist.githubusercontent.com/example/abc123/raw/ip.txt");
  await page.getByRole("button",{name:"发布",exact:true}).click();await openTargets();await selectTargetMode("H3");
  await expect(page.getByLabel("记录名",{exact:true})).toHaveValue("h3.example.com");await expect(page.getByLabel("文件路径",{exact:true})).toHaveValue("results/h3.txt");
  await page.getByLabel("Gist ID",{exact:true}).fill("");await page.getByLabel("文件名",{exact:true}).fill("");
  await expect(gistCard).toContainText("未配置，发布时跳过");await save.click();
  await page.getByRole("button",{name:"测速工作台",exact:true}).click();await history.selectOption(h3RunId);await retry.click();
  await expect(page.getByLabel("发布状态")).toContainText("H3 未配置发布目标");await expect(raw).toHaveCount(0);
  await history.selectOption(tcpRunId);await retry.click();await expect(raw).toHaveAttribute("href","https://gist.githubusercontent.com/example/abc123/raw/ip.txt");
});

test("an unconfigured H3 destination never publishes to the ordinary target",async({page})=>{
  await page.goto("/");await page.getByRole("button",{name:"发布",exact:true}).click();
  await page.locator(".target-settings > summary").filter({hasText:"配置 GitHub Gist"}).click();
  const gistCard=page.locator(".target-section").filter({has:page.getByRole("heading",{name:"GitHub Gist",exact:true})});
  await page.getByLabel("Gist ID",{exact:true}).fill("abc123");await page.getByLabel("文件名",{exact:true}).fill("ip.txt");await page.getByLabel("Gist Personal Access Token",{exact:true}).fill("mock-shared-token");
  await gistCard.locator(".publish-heading [data-slot='switch-content']").click();await page.getByRole("button",{name:"保存设置",exact:true}).click();
  await expect(page.locator(".publish-auto-state")).toContainText("H3：无有效目标，发布时跳过");
  await page.getByRole("tablist",{name:"发布目标模式"}).getByRole("tab",{name:"H3",exact:true}).click();await gistCard.getByRole("button",{name:"测试连接",exact:true}).click();await expect(page.locator(".page-action-status")).toContainText("H3 GitHub Gist 发布目标未配置");
  await page.getByRole("button",{name:"测速工作台",exact:true}).click();await page.getByRole("tab",{name:"H3",exact:true}).click();await page.getByRole("button",{name:/开始测速/}).click();
  await expect(page.getByLabel("发布状态")).toContainText("H3 未配置发布目标",{timeout:10000});await expect(page.getByRole("link",{name:"打开 Gist Raw 文件"})).toHaveCount(0);
});

test("native preflight, reloading active progress and pausing are reachable",async({page})=>{
  await installNative(page);
  await page.addInitScript(()=>{
    let runId="paused";
    const startedAt=new Date().toISOString();
    const resume={baseRunId:runId,options:[],continueBandwidth:{stage:"bandwidth",available:true,input:2,warnings:[]}};
    let saved=false;
    let summary:Record<string,unknown>|undefined;
    const progress=(id:string)=>({runId:id,state:"running",startedAt,stages:[{name:"https",input:4,passed:3,failed:1,durationMs:400,state:"completed",failures:{tls_timeout:1}},{name:"bandwidth",input:3,passed:1,failed:1,durationMs:1300,state:"running",queue:{pool:3,target:2,planned:3,active:1,pending:0,passed:1}}],failures:{tls_timeout:1}});
    window.__nativeApi={
      ...window.__nativeApi,
      Bootstrap:()=>{
        const currentRunId=sessionStorage.getItem("test-active-run")??undefined;
        return {version:"test",history:summary?[summary]:[],currentResultRunId:summary?.runId,resume:saved?resume:{options:[]},
          currentRunId,currentProgress:currentRunId?progress(currentRunId):undefined};
      },
      TestDownloadAddress:({bandwidthTestUrl})=>({host:new URL(bandwidthTestUrl).hostname,sampled:3,passed:0,failures:{tls_timeout:2,http_status:1}}),
      StartRun:request=>{
        if(!saved&&(request.startStage!=="source"||"quick" in request))throw new Error("Expected a standard run");
        if(saved&&(!request.continueBandwidth||request.baseRunId!==resume.baseRunId))throw new Error("Expected bandwidth continuation");
        if(saved)runId="resumed";
        sessionStorage.setItem("test-active-run",runId);
        setTimeout(()=>window.__emitNative("run:progress",progress(runId)),30);
        return runId;
      },
      SaveBandwidthAndStop:()=>{
        saved=true;
        sessionStorage.removeItem("test-active-run");
        summary={runId,state:"cancelled",bandwidthSaved:true,startedAt,finishedAt:new Date().toISOString(),results:[]};
        setTimeout(()=>window.__emitNative("run:complete",summary),30);
        return true;
      },
    };
  });
  await page.goto("/");
  await page.getByRole("button",{name:"设置",exact:true}).click();
  await page.getByLabel("下载测速 URL",{exact:true}).fill("https://download.example.test/sample");
  await page.getByRole("button",{name:"测试下载地址",exact:true}).click();
  await expect(page.getByText(/download.example.test · 0 \/ 3 个候选可下载/)).toContainText("TLS 握手超时 2、HTTP 状态异常 1");

  await page.getByRole("button",{name:"测速工作台",exact:true}).click();
  const controls=page.getByRole("region",{name:"测速控制"});
  await expect(controls.getByLabel("筛选策略")).toHaveCount(0);
  await expect(controls.getByRole("button",{name:"阶段重测"})).toBeVisible();
  await expect(controls.getByRole("button",{name:"本地文件测速"})).toBeVisible();
  await page.getByRole("button",{name:"开始测速",exact:true}).click();
  await expect(page.getByLabel("当前测速进度")).toContainText("新节点通过 1 / 2");
  await page.locator(".run-details > summary").click();
  await expect(page.getByText("TLS 握手超时 1",{exact:true})).toBeVisible();
  await page.reload();
  await expect(page.getByLabel("当前测速进度")).toContainText("新节点通过 1 / 2");
  await expect(page.getByRole("button",{name:"开始测速",exact:true})).toHaveCount(0);
  await page.getByRole("button",{name:"暂停测速",exact:true}).click();
  await expect(page.getByRole("combobox",{name:"查看历史运行"})).toContainText("已暂停");
  await expect(page.getByLabel("发布状态")).toHaveCount(0);
  await page.getByRole("button",{name:"继续测速",exact:true}).click();
  await expect(page.getByLabel("当前测速进度")).toContainText("新节点通过 1 / 2");
});
