import logoOfficialWebp from './official/webp/common/logo_official.png.webp';
import logoOfficialPng from './official/img/common/logo_official.png';

const BLINK_ITEMS = Array.from({ length: 16 }, (_, idx) => `i${idx + 1}`);
const MARQUEE_DOTS = Array.from({ length: 48 }, (_, idx) => idx);

function OfficialLine() {
  return (
    <div class="common-line" aria-hidden="true">
      <div class="common-line__dot">
        {MARQUEE_DOTS.map((idx) => (
          <span key={idx} class="common-line__dot--item js-on" />
        ))}
      </div>
    </div>
  );
}

export function Shell() {
  return <>
<a class="skip-link" href="#main">跳到正文</a>

<div class="common-bg" aria-hidden="true">
  <div class="common-bg__mask" />
  <div class="common-bg__blink">
    {BLINK_ITEMS.map((item) => (
      <span key={item} class={`common-bg__blink--item ${item} js-animation`} />
    ))}
  </div>
</div>

<div class="common-wrap" id="top">

<header class="common-header system-header common-header--portal" id="hero-header">
  <div class="system-header__bg common-header__inner" id="hero-header-bg" aria-hidden="true" />
  <a class="header-logo logo-group" href="#overview" id="logo-home">
    <picture>
      <source srcSet={logoOfficialWebp} type="image/webp" />
      <img src={logoOfficialPng} width={1500} height={579} alt="THE iDOLM@STER MILLION LIVE! THEATER DAYS" />
    </picture>
    <span class="logo-sub-badge">翻译查阅站</span>
  </a>
  <h1 class="common-h1 js-show">
    <span class="common-h1__text" id="hero-ribbon-text">PORTAL</span>
  </h1>
  <div class="hero-account">
    <div class="hero-account__info">
      <div class="hero-account__name">
        <span>MLTD 翻译查阅站</span>
        <span class="write-chip" id="write-chip" title="未配置 GitHub Token，只能查看"></span>
      </div>
      <p class="hero-account__meta" id="header-subtitle">正在载入数据…</p>
    </div>
    <button class="btn btn-utility" id="theme-toggle" type="button" title="切换浅色 / 深色 / 跟随系统主题" aria-label="切换配色主题">主题：自动</button>
  </div>
</header>

<OfficialLine />

<div class="portal-nav-bar app-header">
  <div class="portal-nav-inner">
    <div class="portal-nav-mobile-bar">
      <span class="portal-nav-mobile-title">剧场导航</span>
      <button class="btn nav-menu-toggle" id="nav-menu-toggle" type="button" aria-expanded="false" aria-controls="header-nav" aria-label="展开或收起导航菜单">
        <svg class="ui-icon" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" aria-hidden="true"><path d="M4 6h16M4 12h16M4 18h16"/></svg>
        <span>导航</span>
      </button>
    </div>
    <nav class="portal-nav" aria-label="主导航">
      <ul class="system-navi portal-tabs header-actions" id="header-nav">
        <li class="system-navi__item"><button class="system-navi__item--btn common-button nav-btn" type="button" data-nav="overview">概览</button></li>
        <li class="system-navi__item"><button class="system-navi__item--btn common-button nav-btn" type="button" data-nav="catalogue">全部资源</button></li>
        <li class="system-navi__item"><button class="system-navi__item--btn common-button nav-btn" type="button" data-nav="idols">偶像</button></li>
        <li class="system-navi__item"><button class="system-navi__item--btn common-button nav-btn" type="button" data-nav="topics">专题</button></li>
        <li class="system-navi__item"><button class="system-navi__item--btn common-button nav-btn" type="button" data-nav="search">搜索</button></li>
        <li class="system-navi__item"><button class="system-navi__item--btn common-button nav-btn" type="button" data-nav="personal">我的收藏</button></li>
        <li class="system-navi__item"><button class="system-navi__item--btn common-button nav-btn" type="button" data-nav="images">图片汉化</button></li>
        <li class="system-navi__item"><button class="system-navi__item--btn common-button nav-btn" type="button" data-nav="settings">设置</button></li>
      </ul>
    </nav>
  </div>
</div>

<div class="announce-block fatal" id="fatal" hidden>
  <div class="announce-block__item">
    <div class="announce-inner">
      <div class="announce-ttl"><span class="announce-ttl__txt">数据载入失败</span></div>
      <p class="announce-dtl__txt" id="fatal-detail"></p>
      <p class="announce-dtl__notes">内容暂时无法载入，请刷新页面或稍后再试。</p>
    </div>
  </div>
</div>

<main id="main" class="portal-main" tabIndex={-1}>

  {/* ============================ 概览 ============================ */}
  <section class="view" id="view-overview">
    <div class="system-block">
      <div class="system-block__head">
        <h2 class="system-h2 js-show"><span class="system-h2__wrap"><span class="system-h2__txt" id="hero-title">翻译进度总览</span></span></h2>
      </div>

      <div class="system-details__block">
        <div class="system-details__block--wrap">
          <div class="hero card">
            <div class="hero-main">
              <p class="hero-meta" id="hero-meta"></p>
              <div class="progress-row">
                <div class="progress-track"><div class="progress-fill" id="hero-progress"></div></div>
                <span class="progress-value" id="hero-progress-value">0%</span>
              </div>
              <div class="stat-row" id="stat-row"></div>
            </div>
            <div class="hero-side">
              <button class="common-button button-gold" id="hero-random-song" type="button">
                <svg class="ui-icon" width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true"><path d="M9 18V5l12-2v13"/><circle cx="6" cy="18" r="3"/><circle cx="18" cy="16" r="3"/></svg>
                <span>随机一首歌</span>
              </button>
              <button class="common-button btn-official-blk btn-official-blk--rect" id="hero-untranslated" type="button">
                <svg class="ui-icon" width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true"><circle cx="11" cy="11" r="7"/><path d="M21 21l-4.35-4.35"/></svg>
                <span>只看未翻译</span>
              </button>
              <button class="btn hero-reload-btn" id="btn-reload-data" type="button">
                <svg class="ui-icon" width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true"><path d="M21 12a9 9 0 1 1-3-6.7L21 8"/><path d="M21 3v5h-5"/></svg>
                <span>重新拉取数据</span>
              </button>
            </div>
          </div>
        </div>
      </div>

      <div class="system-details__block">
        <div class="system-details__block--wrap">
          <div class="system-h3-wrap"><h3 class="system-h3"><span class="system-h3__txt">资源分类</span></h3></div>
          <div class="domain-tabs" id="domain-tabs"></div>
          <div class="category-grid" id="category-grid"></div>
          <p class="empty" id="category-empty" hidden></p>
        </div>
      </div>

      <div class="system-details__block">
        <div class="system-details__block--wrap">
          <div class="system-h3-wrap"><h3 class="system-h3"><span class="system-h3__txt">歌曲歌词</span></h3></div>
          <div class="filters card song-filters">
            <label class="field grow"><span>搜索歌曲</span>
              <input class="input" id="song-search" type="search" placeholder="曲名 / 默认歌唱偶像…" />
            </label>
            <label class="field"><span>默认歌唱偶像</span>
              <select class="input" id="song-idol"><option value="">全部偶像</option></select>
            </label>
            <label class="field checkbox"><input id="song-group" type="checkbox" checked /><span>同曲合并展示</span></label>
            <label class="field"><span>歌曲属性</span><select class="input" id="song-attribute"><option value="">全部属性</option><option>Princess</option><option>Fairy</option><option>Angel</option><option value="All">全属性</option></select></label>
            <label class="field"><span>演唱形式</span><select class="input" id="song-cast"><option value="">全部形式</option><option value="solo">独唱</option><option value="unit">组合</option><option value="all">全员</option><option value="unknown">资料待补充</option></select></label>
          </div>
          <p class="hint tabular" id="song-grid-count" role="status" aria-live="polite"></p>
          <div class="song-grid" id="song-grid"></div>
          <div class="pager" id="song-grid-pager"></div>
          <p class="empty" id="song-grid-empty" hidden>没有匹配的歌曲。</p>
        </div>
      </div>
    </div>
  </section>

  {/* ============================ 索引浏览 ============================ */}
  <section class="view" id="view-catalogue" hidden>
    <div class="system-block">
      <div class="system-block__head view-head-wrap">
        <div class="view-head-bar">
          <button class="btn btn-back" id="catalogue-back" type="button">← 返回概览</button>
          <h2 class="system-h2 js-show"><span class="system-h2__wrap"><span class="system-h2__txt" id="catalogue-title">全部资源</span></span></h2>
        </div>
        <p class="hero-meta" id="catalogue-meta"></p>
      </div>

      <div class="system-details__block">
        <div class="system-details__block--wrap">
          <div class="filters card">
            <label class="field">
              <span>分类</span>
              <select class="input" id="filter-category"></select>
            </label>
            <label class="field">
              <span>来源</span>
              <select class="input" id="filter-channel">
                <option value="">全部来源</option>
                <option value="assets">Assets 仓（译文）</option>
                <option value="client">Client 仓（客户端清单）</option>
              </select>
            </label>
            <label class="field">
              <span id="filter-idol-label">偶像</span>
              <select class="input" id="filter-idol"><option value="">全部</option></select>
            </label>
            <label class="field">
              <span>翻译状态</span>
              <select class="input" id="filter-status">
                <option value="">全部</option>
                <option value="untranslated">未翻译（有未译行）</option>
                <option value="pending">待确认</option>
                <option value="complete">已翻译（全部译完）</option>
              </select>
            </label>
            <label class="field grow">
              <span>关键字</span>
              <input class="input" id="filter-keyword" type="search" placeholder="资源名 / 曲名 / item_key" />
            </label>
            <label class="field">
              <span>排序</span>
              <select class="input" id="filter-sort">
                <option value="default">默认顺序</option>
                <option value="progress-asc">进度从低到高</option>
                <option value="progress-desc">进度从高到低</option>
                <option value="size-desc">行数从多到少</option>
                <option value="name">名称</option>
              </select>
            </label>
            <label class="field checkbox" id="filter-song-group-field"><input id="filter-song-group" type="checkbox" checked /><span>同曲合并展示</span></label>
            <label class="field" id="filter-song-attribute-field"><span>歌曲属性</span><select class="input" id="filter-song-attribute"><option value="">全部属性</option><option>Princess</option><option>Fairy</option><option>Angel</option><option value="All">全属性</option></select></label>
            <label class="field" id="filter-song-cast-field"><span>演唱形式</span><select class="input" id="filter-song-cast"><option value="">全部形式</option><option value="solo">独唱</option><option value="unit">组合</option><option value="all">全员</option><option value="unknown">资料待补充</option></select></label>
          </div>
        </div>
      </div>

      <div class="system-details__block">
        <div class="system-details__block--wrap">
          <p class="hint tabular" id="catalogue-results" role="status" aria-live="polite"></p>
          <p class="empty" id="catalogue-empty" hidden>没有匹配的资源。</p>
          <div class="bundle-list" id="bundle-list"></div>
          <div class="pager" id="catalogue-pager"></div>
        </div>
      </div>
    </div>
  </section>

  {/* ============================ 对照阅读 ============================ */}
  <section class="view" id="view-read" hidden>
    <div class="system-block">
      <div class="system-block__head view-head-wrap">
        <div class="view-head-bar">
          <button class="btn btn-back" id="read-back" type="button">← 返回列表</button>
          <h2 class="system-h2 js-show"><span class="system-h2__wrap"><span class="system-h2__txt" id="read-title">—</span></span></h2>
          <div class="library-actions" id="read-personal-actions"></div>
        </div>
        <p class="hero-meta" id="read-meta"></p>
        <div class="read-counts" id="read-counts"></div>
      </div>

      <div class="system-details__block">
        <div class="system-details__block--wrap">
          <div class="card page-bar" id="read-pagebar">
            <div class="page-nav" id="read-page-nav" hidden>
              <button class="btn" id="read-page-prev" type="button">‹ 上一页</button>
              <label class="field page-field">
                <span>数据页</span>
                <select class="input" id="read-page-select"></select>
              </label>
              <span class="page-total" id="read-page-total"></span>
              <button class="btn" id="read-page-next" type="button">下一页 ›</button>
              <span class="page-info" id="read-page-info"></span>
            </div>
            <span class="page-window" id="read-window"></span>
            <span class="kbd-hint" aria-hidden="true">快捷键：<kbd>/</kbd> 搜索 · <kbd>[</kbd> <kbd>]</kbd> 翻页</span>
          </div>

          <div class="filters card" id="read-song-options" hidden>
            <label class="field grow"><span>歌词版本</span><select class="input" id="read-song-version"></select></label>
            <details class="song-singers"><summary id="read-song-singers-summary"></summary><p id="read-song-singers"></p></details>
          </div>
          <div class="reader-related card" id="read-related"></div>
          <details class="disclosure-panel reader-idols" id="read-idols-block" hidden><summary>相关偶像 · 查看主页</summary><div class="library-actions" id="read-idol-links"></div></details>

          <div class="filters card read-toolbar">
            <label class="field grow">
              <span>本资源内搜索</span>
              <input class="input" id="read-search" type="search" placeholder="日文 / 中文 / item_key" />
            </label>
            <label class="field">
              <span>状态</span>
              <select class="input" id="read-status">
                <option value="">全部</option>
                <option value="untranslated">未翻译</option>
                <option value="pending">待确认</option>
                <option value="accepted">已确认</option>
                <option value="not_needed">无需翻译</option>
              </select>
            </label>
            <label class="field">
              <span>显示</span>
              <select class="input" id="read-display">
                <option value="both">日中对照（上下）</option>
                <option value="split">左右并排对照</option>
                <option value="source">仅日文</option>
                <option value="translation">仅中文</option>
              </select>
            </label>
            <label class="field">
              <span>字号</span>
              <select class="input" id="read-size">
                <option value="normal">标准</option>
                <option value="large">大</option>
                <option value="xlarge">特大</option>
              </select>
            </label>
            <label class="field checkbox">
              <input type="checkbox" id="read-highlight" checked />
              <span>高亮术语与偶像名</span>
            </label>
          </div>
        </div>
      </div>

      <div class="system-details__block">
        <div class="system-details__block--wrap">
          <p class="empty" id="read-empty" hidden>没有匹配的句子。</p>
          <ol class="line-list" id="line-list"></ol>
          <div class="pager" id="read-pager"></div>
        </div>
      </div>
    </div>
  </section>

  {/* ============================ 偶像列表 ============================ */}
  <section class="view" id="view-idols" hidden>
    <div class="system-block">
      <div class="system-block__head">
        <h2 class="system-h2 js-show"><span class="system-h2__wrap"><span class="system-h2__txt">偶像主页</span></span></h2>
        <p class="hint section-lead">从偶像出发，浏览歌曲、剧情和生日纪念。</p>
      </div>
      <div class="system-details__block">
        <div class="system-details__block--wrap">
          <form class="filters card" id="idols-form"><label class="field grow"><span>寻找偶像</span><input class="input" id="idols-query" type="search" placeholder="中文或日文名字" /></label><button class="btn btn-primary" type="submit">查找</button></form>
          <p class="hint tabular" id="idols-count" role="status"></p>
          <div class="idol-grid" id="idols-list"></div>
        </div>
      </div>
    </div>
  </section>

  {/* ============================ 偶像详情 ============================ */}
  <section class="view" id="view-idol" hidden>
    <div class="system-block">
      <div class="system-block__head view-head-wrap">
        <div class="view-head-bar">
          <button class="btn btn-back" type="button" data-nav="idols">← 全部偶像</button>
          <h2 class="system-h2 js-show"><span class="system-h2__wrap"><span class="system-h2__txt" id="idol-name">偶像主页</span></span></h2>
        </div>
        <p class="hint section-lead" id="idol-description"></p>
      </div>
      <div class="system-details__block">
        <div class="system-details__block--wrap">
          <div class="domain-tabs library-tabs" id="idol-tabs"></div>
          <div id="idol-content"></div>
        </div>
      </div>
    </div>
  </section>

  {/* ============================ 专题列表 ============================ */}
  <section class="view" id="view-topics" hidden>
    <div class="system-block">
      <div class="system-block__head">
        <h2 class="system-h2 js-show"><span class="system-h2__wrap"><span class="system-h2__txt">专题与连续阅读</span></span></h2>
        <p class="hint section-lead">按活动、主线、周年与生日纪念浏览；有明确顺序的故事可连续阅读。</p>
      </div>
      <div class="system-details__block">
        <div class="system-details__block--wrap">
          <form class="filters card" id="topics-form"><label class="field grow"><span>寻找专题</span><input class="input" id="topics-query" type="search" placeholder="标题或故事简介" /></label><label class="field"><span>类型</span><select class="input" id="topics-kind"><option value="">全部专题</option><option value="event">活动</option><option value="main">主线</option><option value="anniversary">周年</option><option value="special">特别企划</option><option value="birthday">生日</option></select></label><button class="btn btn-primary" type="submit">查找</button></form>
          <p class="hint tabular" id="topics-count" role="status"></p>
          <div id="topics-list"></div>
        </div>
      </div>
    </div>
  </section>

  {/* ============================ 专题详情 ============================ */}
  <section class="view" id="view-topic" hidden>
    <div class="system-block">
      <div class="system-block__head view-head-wrap">
        <div class="view-head-bar">
          <button class="btn btn-back" type="button" data-nav="topics">← 全部专题</button>
          <h2 class="system-h2 js-show"><span class="system-h2__wrap"><span class="system-h2__txt" id="topic-name">专题</span></span></h2>
        </div>
        <p class="hint section-lead" id="topic-description"></p>
      </div>
      <div class="system-details__block">
        <div class="system-details__block--wrap">
          <div id="topic-content"></div>
        </div>
      </div>
    </div>
  </section>

  {/* ============================ 我的收藏 ============================ */}
  <section class="view" id="view-personal" hidden>
    <div class="system-block">
      <div class="system-block__head">
        <h2 class="system-h2 js-show"><span class="system-h2__wrap"><span class="system-h2__txt">我的收藏与阅读</span></span></h2>
        <p class="hint section-lead" id="personal-note"></p>
      </div>
      <div class="system-details__block">
        <div class="system-details__block--wrap">
          <div class="filters card">
            <button class="btn" id="personal-export" type="button">导出备份</button>
            <label class="btn import-label">导入备份<input id="personal-import" type="file" accept="application/json,.json" /></label>
            <button class="btn" id="personal-clear" type="button">清空阅读记录</button>
          </div>
        </div>
      </div>
      <div class="system-details__block">
        <div class="system-details__block--wrap">
          <div class="system-h3-wrap"><h3 class="system-h3"><span class="system-h3__txt" id="personal-favorites-count">收藏</span></h3></div>
          <div id="personal-favorites"></div>
        </div>
      </div>
      <div class="system-details__block">
        <div class="system-details__block--wrap">
          <div class="system-h3-wrap"><h3 class="system-h3"><span class="system-h3__txt" id="personal-recent-count">最近阅读</span></h3></div>
          <div id="personal-recent"></div>
        </div>
      </div>
    </div>
  </section>

  {/* ============================ 多版本歌词对照 ============================ */}
  <section class="view" id="view-compare" hidden>
    <div class="system-block">
      <div class="system-block__head view-head-wrap">
        <div class="view-head-bar">
          <button class="btn btn-back" type="button" data-nav="catalogue">← 歌曲目录</button>
          <h2 class="system-h2 js-show"><span class="system-h2__wrap"><span class="system-h2__txt" id="compare-title">多版本歌词对照</span></span></h2>
        </div>
        <p class="hint section-lead">按歌词段落对应，重复的副歌也会保留各自的位置。</p>
      </div>
      <div class="system-details__block">
        <div class="system-details__block--wrap">
          <div class="filters card"><label class="field grow"><span>左侧版本</span><select class="input" id="compare-left"></select></label><label class="field grow"><span>右侧版本</span><select class="input" id="compare-right"></select></label><label class="field checkbox"><input id="compare-only" type="checkbox" /><span>只看差异</span></label><label class="field checkbox"><input id="compare-whitespace" type="checkbox" /><span>忽略原文空白差异</span></label></div>
        </div>
      </div>
      <div class="system-details__block">
        <div class="system-details__block--wrap">
          <p class="hint tabular" id="compare-summary" role="status"></p>
          <div id="compare-lines"></div>
        </div>
      </div>
    </div>
  </section>

  {/* ============================ 全站搜索 ============================ */}
  <section class="view" id="view-search" hidden>
    <div class="system-block">
      <div class="system-block__head">
        <h2 class="system-h2 js-show"><span class="system-h2__wrap"><span class="system-h2__txt">全站正文搜索</span></span></h2>
        <p class="hint section-lead">搜索日文原文与中文译文，点击结果可直达对应段落。</p>
      </div>
      <div class="system-details__block">
        <div class="system-details__block--wrap">
          <form class="filters card" id="search-form"><label class="field grow"><span>正文关键词</span><input class="input" id="search-query" type="search" maxLength={100} required placeholder="中文或日文正文" /></label><label class="field"><span>范围</span><select class="input" id="search-scope"><option value="all">全站</option><option value="lyrics">歌词</option><option value="story">剧情</option><option value="card">卡片内容</option><option value="dialogue">剧场日常</option><option value="birth">生日</option><option value="system">界面与系统</option></select></label><label class="field"><span>相关偶像</span><select class="input" id="search-idol"><option value="">全部偶像</option></select></label><label class="field"><span>翻译状态</span><select class="input" id="search-state"><option value="">全部</option><option value="accepted">已确认</option><option value="untranslated">未翻译</option><option value="pending">待确认</option><option value="not_needed">无需翻译</option></select></label><button class="btn btn-primary" type="submit">搜索</button><button class="btn" id="search-cancel" type="button" disabled>停止搜索</button></form>
        </div>
      </div>
      <div class="system-details__block">
        <div class="system-details__block--wrap">
          <p class="hint tabular" id="search-status" role="status" aria-live="polite"></p>
          <div id="search-results"></div>
          <div class="pager" id="search-pager"></div>
        </div>
      </div>
    </div>
  </section>

  {/* ============================ 图片 ============================ */}
  <section class="view" id="view-images" hidden>
    <div class="system-block">
      <div class="system-block__head">
        <h2 class="system-h2 js-show"><span class="system-h2__wrap"><span class="system-h2__txt">图片汉化</span></span></h2>
        <p class="hero-meta" id="images-meta"></p>
        <p class="hint section-lead" id="images-coverage-note"></p>
      </div>

      <div class="system-details__block">
        <div class="system-details__block--wrap">
          <div class="stat-row image-summary" id="image-summary"></div>
          <div class="filters card">
            <div class="domain-tabs" id="image-category-tabs"></div>
            <label class="field">
              <span>汉化状态</span>
              <select class="input" id="image-status">
                <option value="all">全部状态</option>
                <option value="localized">已汉化</option>
                <option value="unlocalized">未汉化（含待确认）</option>
                <option value="original_only">已收录未汉化</option>
                <option value="submitted">已提交汉化（待审核）</option>
                <option value="pending">待确认</option>
                <option value="derived">缩略图（随原图）</option>
                <option value="not_needed">无需汉化</option>
              </select>
            </label>
            <label class="field">
              <span>原图</span>
              <select class="input" id="image-original">
                <option value="all">全部</option>
                <option value="available">可查看原图</option>
                <option value="missing">原图暂不可查看</option>
              </select>
            </label>
            <label class="field grow">
              <span>关键字</span>
              <input class="input" id="image-search" type="search" placeholder="资源名 / 文件名 / 分类" />
            </label>
            <label class="field">
              <span>排序</span>
              <select class="input" id="image-sort">
                <option value="default">待处理优先</option>
                <option value="name">任务名</option>
                <option value="size">尺寸</option>
              </select>
            </label>
            <button class="btn btn-ghost" id="image-reset" type="button">重置筛选</button>
          </div>
        </div>
      </div>

      <div class="system-details__block">
        <div class="system-details__block--wrap">
          <p class="hint">确认原图无需汉化后可点击标记，支持撤销。标记保存到资源仓库，需要在设置中配置 GitHub Token。</p>
          <p class="hint" id="image-review-feedback" role="status" aria-live="polite" hidden></p>
          <p class="hint tabular" id="image-results" role="status" aria-live="polite"></p>
          <div class="image-columns" aria-hidden="true"><span>图片信息</span><span>日文原图</span><span>汉化图片</span></div>
          <div class="image-grid" id="image-grid"></div>
          <p class="empty" id="image-empty" hidden>没有匹配的图片任务。</p>
          <div class="pager" id="image-pager"></div>
        </div>
      </div>
    </div>
  </section>

  {/* ============================ 设置 ============================ */}
  <section class="view" id="view-settings" hidden>
    <div class="system-block">
      <div class="system-block__head">
        <h2 class="system-h2 js-show"><span class="system-h2__wrap"><span class="system-h2__txt">设置</span></span></h2>
        <p class="hero-meta">所有凭据只存在这台浏览器的 localStorage 里，不会发给任何服务器：页面本身是纯静态的。</p>
      </div>

      <div class="system-details__block">
        <div class="system-details__block--wrap">
          <div class="system-h3-wrap"><h3 class="system-h3"><span class="system-h3__txt">GitHub Token（单行修改用）</span></h3></div>
          <div class="card settings-card">
            <p class="hint">
              填入一个只勾选目标翻译仓库 <code>Contents: Read and write</code> 的 fine-grained token，
              就能在阅读页直接改一行译文并提交。留空则整站只读。
            </p>
            <div class="settings-row">
              <a class="common-button button-gold" id="pat-create-fine" href="#" target="_blank" rel="noopener">① 一键新建 Token</a>
              <a class="btn" id="pat-create-classic" href="#" target="_blank" rel="noopener">或：用经典 Token（勾好权限）</a>
            </div>
            <form class="settings-row" id="pat-form">
              <input class="input grow" id="pat-input" type="password" autoComplete="off" spellcheck={false} placeholder="github_pat_…（只保存在本机）" aria-label="GitHub Personal Access Token" />
              <button class="btn" id="pat-toggle-vis" type="button">显示</button>
              <button class="btn btn-primary" id="pat-save" type="button">保存</button>
              <button class="btn" id="pat-verify" type="button">验证</button>
              <button class="btn btn-danger" id="pat-clear" type="button">清除</button>
            </form>
            <p class="settings-status" id="pat-status"></p>
            <details class="disclosure-panel pat-guide" id="pat-guide">
              <summary>不会建 Token？点开看 4 步（含权限怎么勾）</summary>
              <ol class="pat-steps">
                <li>点上面的「① 一键新建 Token」，打开 GitHub 的细粒度 Token 页面。</li>
                <li>
                  <b>Token name</b> 随便填；<b>Expiration</b> 选 90 days；
                  <b>Repository access</b> 选 <b>Only select repositories</b> → 勾选 <code id="pat-guide-repo">目标翻译仓库</code>。
                </li>
                <li>
                  <b>Permissions → Repository permissions</b> → 找到 <b>Contents</b> → 改成
                  <b>Read and write</b>（Metadata 会自动跟着变 Read-only，正常）。
                </li>
                <li>
                  点 <b>Generate token</b>，复制出现的 <code>github_pat_…</code>（<b>只显示这一次</b>），
                  回到上面的输入框粘贴 → 保存 → 验证。
                </li>
              </ol>
              <p class="hint">
                嫌麻烦可以走另一条：<b>经典 Token</b> 链接已经预勾好 <code>public_repo</code>，
                点 Generate 复制即可；代价是它对你名下<b>所有公开仓库</b>都有读写权限，而细粒度 Token 只给一个仓库。
              </p>
              <p class="hint">
                Token 只存在这台浏览器的 <code>localStorage</code>，只发给 <code>api.github.com</code>；
                不要贴进聊天或别的网站。怀疑泄露就去
                <a href="https://github.com/settings/tokens" target="_blank" rel="noopener">tokens 列表</a> Revoke 掉重开一个。
                完整排错对照表见仓库里的 <code>docs/GITHUB-TOKEN.md</code>。
              </p>
            </details>
          </div>
        </div>
      </div>

      <div class="system-details__block">
        <div class="system-details__block--wrap">
          <div class="system-h3-wrap"><h3 class="system-h3"><span class="system-h3__txt">AI 草稿（可选）</span></h3></div>
          <div class="card settings-card">
            <p class="hint">
              自带 endpoint 与 key，浏览器直连服务商；只用来生成草稿，不会自动提交。
            </p>
            <div class="settings-row">
              <input class="input grow" id="ai-endpoint" type="url" placeholder="https://api.example.com/v1/chat/completions" aria-label="AI 接口地址" />
            </div>
            <form class="settings-row" id="ai-form">
              <input class="input grow" id="ai-key" type="password" autoComplete="off" placeholder="API Key" aria-label="AI API Key" />
              <input class="input" id="ai-model" placeholder="model" aria-label="AI 模型名称" />
              <button class="btn btn-primary" id="ai-save" type="button">保存</button>
              <button class="btn" id="ai-test" type="button">测试连接</button>
              <button class="btn btn-danger" id="ai-clear" type="button">清除</button>
            </form>
            <p class="settings-status" id="ai-status"></p>
          </div>
        </div>
      </div>

      <div class="system-details__block">
        <div class="system-details__block--wrap">
          <div class="system-h3-wrap"><h3 class="system-h3"><span class="system-h3__txt">数据来源</span></h3></div>
          <div class="card settings-card">
            <dl class="kv" id="settings-sources"></dl>
            <div class="settings-row">
              <button class="btn" id="settings-reload" type="button">重新拉取数据</button>
              <span class="hint">内容会定期更新；刚保存的修改将在下次更新后出现在页面里。</span>
            </div>
          </div>
        </div>
      </div>

      <div class="system-details__block">
        <div class="system-details__block--wrap">
          <div class="system-h3-wrap"><h3 class="system-h3"><span class="system-h3__txt">怎么用</span></h3></div>
          <div class="card settings-card">
            <ul class="help-list">
              <li>从分类、偶像主页或专题进入，浏览日中对照内容；正文搜索（快捷键 <code>/</code>）可以直达匹配段落。</li>
              <li>歌词可按属性和演唱形式筛选，同曲的不同版本可切换阅读或并排对照；阅读页按 <code>[</code> / <code>]</code> 翻页。</li>
              <li>点击收藏保存喜欢的内容；「我的收藏」也会记录最近阅读和阅读位置，可导入、导出备份。</li>
              <li>有明确章节顺序的专题支持上一章、下一章；生日与周年纪念也可单独浏览。</li>
              <li>维护者可在阅读页修改译文；提交前会核对原文，避免覆盖已经变化的内容。</li>
            </ul>
          </div>
        </div>
      </div>
    </div>
  </section>

</main>

<footer class="footer portal-footer site-footer" aria-label="版权与鸣谢">
  <nav class="footer-navi" aria-label="页脚导航">
    <div class="footer-navi__item"><button type="button" class="footer-navi__item--link" data-nav="overview">概览</button></div>
    <div class="footer-navi__item"><button type="button" class="footer-navi__item--link" data-nav="catalogue">全部资源</button></div>
    <div class="footer-navi__item"><button type="button" class="footer-navi__item--link" data-nav="idols">偶像</button></div>
    <div class="footer-navi__item"><button type="button" class="footer-navi__item--link" data-nav="topics">专题</button></div>
    <div class="footer-navi__item"><button type="button" class="footer-navi__item--link" data-nav="search">搜索</button></div>
    <div class="footer-navi__item"><button type="button" class="footer-navi__item--link" data-nav="personal">我的收藏</button></div>
    <div class="footer-navi__item"><button type="button" class="footer-navi__item--link" data-nav="images">图片汉化</button></div>
    <div class="footer-navi__item"><button type="button" class="footer-navi__item--link" data-nav="settings">设置</button></div>
  </nav>
  <OfficialLine />
  <div class="stage-footer">
    <p>非官方汉化查阅站。原作与人工翻译、校对、字幕、图片等成果的权利归相应权利人所有；公开查阅与鸣谢不代表使用授权。</p>
    <p>©窪岡俊之 THE IDOLM@STER™&amp; ©Bandai Namco Entertainment Inc.</p>
    <p>
      <a href="https://github.com/kohakunamori/MLTDTranslationPortal/blob/master/COPYRIGHT.md" target="_blank" rel="noopener noreferrer">版权与内容使用声明</a>
      · <a href="https://github.com/kohakunamori/MLTDTranslationPortal/blob/master/ACKNOWLEDGEMENTS.md" target="_blank" rel="noopener noreferrer">鸣谢与来源</a>
      · <a href="https://github.com/kohakunamori/MLTDTranslationAssets/blob/main/ACKNOWLEDGEMENTS.md" target="_blank" rel="noopener noreferrer">人工参考署名</a>
    </p>
  </div>
</footer>

</div>

{/* ============================ 图片灯箱 ============================ */}
<div class="modal" id="lightbox" role="dialog" aria-modal="true" aria-labelledby="lightbox-title" hidden>
  <div class="modal-backdrop" data-close="lightbox"></div>
  <div class="modal-panel lightbox-panel">
    <div class="modal-head">
      <div class="system-h3-wrap modal-h3-wrap"><h3 class="system-h3"><span class="system-h3__txt" id="lightbox-title">—</span></h3></div>
      <div class="lightbox-head-controls">
        <div class="lightbox-mode-group" role="group" aria-label="对照视图模式">
          <button class="btn btn-sm active" id="lightbox-mode-compare" type="button">并排对照</button>
          <button class="btn btn-sm" id="lightbox-mode-original" type="button">仅原图</button>
          <button class="btn btn-sm" id="lightbox-mode-localized" type="button">仅汉化图</button>
        </div>
        <button class="btn btn-ghost" type="button" data-close="lightbox">关闭</button>
      </div>
    </div>
    <div class="lightbox-body">
      <div class="lightbox-compare">
        <figure class="lightbox-figure" id="lightbox-figure-original">
          <figcaption>日文原图</figcaption>
          <canvas id="lightbox-original" role="img" aria-label="拼接后的日文原图"></canvas>
          <p class="empty" id="lightbox-original-missing" hidden>原图尚未发布</p>
        </figure>
        <figure class="lightbox-figure" id="lightbox-figure-localized">
          <figcaption>汉化图片</figcaption>
          <canvas id="lightbox-image" role="img" aria-label="拼接后的汉化图片"></canvas>
          <p class="empty" id="lightbox-image-missing" hidden>图片不可用</p>
        </figure>
      </div>
    </div>
    <div class="modal-foot">
      <div class="lightbox-meta" id="lightbox-meta"></div>
      <div class="lightbox-actions">
        <button class="btn btn-sm" id="lightbox-prev" type="button" title="上一张（←）">‹ 上一张</button>
        <button class="btn btn-sm" id="lightbox-next" type="button" title="下一张（→）">下一张 ›</button>
        <span id="lightbox-review-actions"></span>
        <a class="btn btn-ghost" id="lightbox-download-original" href="#" download>下载原图</a>
        <a class="btn btn-primary" id="lightbox-download" href="#" download>下载汉化图</a>
      </div>
    </div>
  </div>
</div>

{/* ============================ 图片汉化投稿 ============================ */}
<div class="modal" id="image-submit-modal" role="dialog" aria-modal="true" aria-labelledby="image-submit-title" hidden>
  <div class="modal-backdrop" data-close="image-submit"></div>
  <form class="modal-panel lightbox-panel image-submit-panel" id="image-submit-form">
    <div class="modal-head">
      <div class="system-h3-wrap modal-h3-wrap"><h3 class="system-h3"><span class="system-h3__txt" id="image-submit-title">提交汉化图</span></h3></div>
      <button class="btn btn-ghost" type="button" data-close="image-submit">关闭</button>
    </div>
    <div class="modal-body">
      <p class="hint" id="image-submit-size"></p>
      <label class="field"><span>选择汉化后的完整图片</span><input class="input" id="image-submit-file" type="file" accept="image/png,.png" /></label>
      <label class="field"><span>投稿备注（可选）</span><textarea class="input" id="image-submit-note" maxLength={1000} rows={2} placeholder="说明修改内容、译名或需要审核的地方"></textarea></label>
      <p class="hint">请保持完整原图的尺寸和布局。投稿会进入待审核列表，审核后按图片发布流程处理。</p>
      <div class="lightbox-compare image-submit-preview">
        <figure class="lightbox-figure"><figcaption>完整原图</figcaption><canvas id="image-submit-original" role="img" aria-label="投稿对照原图" hidden></canvas></figure>
        <figure class="lightbox-figure"><figcaption>汉化投稿（待审核）</figcaption><canvas id="image-submit-candidate" role="img" aria-label="汉化投稿完整图预览" hidden></canvas></figure>
      </div>
    </div>
    <div class="modal-foot">
      <p class="hint" id="image-submit-message" role="status" aria-live="polite"></p>
      <button class="btn btn-primary" id="image-submit-save" type="submit" disabled>提交汉化图</button>
    </div>
  </form>
</div>

{/* ============================ 写入确认 ============================ */}
<div class="modal" id="confirm-modal" role="dialog" aria-modal="true" aria-labelledby="confirm-title" hidden>
  <div class="modal-backdrop" data-close="confirm"></div>
  <div class="modal-panel">
    <div class="modal-head">
      <div class="system-h3-wrap modal-h3-wrap"><h3 class="system-h3"><span class="system-h3__txt" id="confirm-title">确认提交到 GitHub</span></h3></div>
      <button class="btn btn-ghost" type="button" data-close="confirm">取消</button>
    </div>
    <div class="modal-body" id="confirm-body"></div>
    <div class="modal-foot">
      <span class="hint" id="confirm-hint">提交会直接写入目标仓库的默认分支（或数据里记录的分支）。</span>
      <div class="lightbox-actions">
        <button class="btn" type="button" data-close="confirm">取消</button>
        <button class="btn btn-primary" id="confirm-ok" type="button">确认提交</button>
      </div>
    </div>
  </div>
</div>

<div class="toast" id="toast" role="status" aria-live="polite" hidden></div>
  </>;
}
