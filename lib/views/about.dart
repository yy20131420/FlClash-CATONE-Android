import 'dart:async';

import 'package:fl_clash/common/common.dart';
import 'package:fl_clash/enum/enum.dart';
import 'package:fl_clash/providers/providers.dart';
import 'package:fl_clash/state.dart';
import 'package:fl_clash/ui/icons/icons.dart';
import 'package:fl_clash/widgets/widgets.dart';
import 'package:flutter/foundation.dart' show LicenseRegistry;
import 'package:flutter/widgets.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

String _localeText(
  BuildContext context, {
  required String zh,
  required String en,
}) => Localizations.localeOf(context).languageCode == 'zh' ? zh : en;

@immutable
class Contributor {
  final String avatar;
  final String name;

  const Contributor({required this.avatar, required this.name});
}

class AboutView extends ConsumerWidget {
  const AboutView({super.key});

  static const _contributors = [
    Contributor(avatar: 'assets/images/avatar/june2.jpg', name: 'June2'),
    Contributor(avatar: 'assets/images/avatar/arue.jpg', name: 'Arue'),
  ];

  Future<void> _checkUpdate(BuildContext context, WidgetRef ref) async {
    if (ref.read(loadingProvider(LoadingTag.checkUpdate))) return;
    final commonAction = ref.read(commonActionProvider.notifier);
    final channel = ref.read(appSettingProvider).updateChannel;
    final result = await globalState.loadingRun(
      () async => (release: await request.checkForUpdate(channel)),
      title: context.appLocalizations.checkUpdate,
      tag: LoadingTag.checkUpdate,
    );
    if (result == null) return;
    unawaited(
      commonAction.checkUpdateResultHandle(data: result.release, isUser: true),
    );
  }

  Widget _buildLinkItem({
    required Glyph glyph,
    required String title,
    required String url,
    required String label,
  }) {
    return ListItem(
      leading: _GlyphBadge(glyph: glyph),
      title: Text(title),
      subtitle: Text(label, maxLines: 1, overflow: TextOverflow.ellipsis),
      trailing: const GlyphIcon(AppGlyphs.openExternal),
      onTap: () {
        dialogs.openUrl(url);
      },
    );
  }

  Future<void> _showOpenSourceInfo(BuildContext context) async {
    final packageInfo = globalState.packageInfo;
    final clientBuild = '${packageInfo.version}+${packageInfo.buildNumber}';
    final message = _localeText(
      context,
      zh:
          '''CATONE 版本：开发构建，尚未公开发布。
CATONE Protocol：尚未实现，协议版本尚未定义。
客户端构建版本：$clientBuild
Mihomo 内核版本：1.10.0；锁定源码提交：fea29264f541cba170bb8b7dda84697aa1dbcc3b。

CATONE 项目主页与项目仓库：尚未发布。GitHub 用户主页：https://github.com/yy20131420
基础项目：FlClash v0.9.5。原作者及原项目：chen08209 / FlClash。
FlClash 原项目：https://github.com/chen08209/FlClash
原项目 Releases：https://github.com/chen08209/FlClash/releases
原项目许可证：GPL-3.0。第三方组件按其各自许可证授权，可在本页查看随应用注册的许可证文本。
版权联系：gcdwscn@gmail.com

「CATONE 是基于 FlClash 开源项目进行二次开发的独立项目，并非 FlClash 官方版本。FlClash 原项目的著作权及相关权利归原作者和相应权利人所有。本项目保留原项目的版权声明及许可证要求。」

本次修改仅更新关于页项目资料与构建标识；未集成 CATONE 协议引擎，也未修改 Mihomo 内核。''',
      en:
          '''CATONE version: development build; not publicly released.
CATONE Protocol: not implemented; no protocol version has been assigned.
Client build: $clientBuild
Mihomo kernel: 1.10.0; pinned source commit: fea29264f541cba170bb8b7dda84697aa1dbcc3b.

CATONE homepage and project repository: not yet published. GitHub profile: https://github.com/yy20131420
Base project: FlClash v0.9.5. Original author/project: chen08209 / FlClash.
FlClash source: https://github.com/chen08209/FlClash
Original releases: https://github.com/chen08209/FlClash/releases
Original license: GPL-3.0. Third-party components retain their respective licenses; bundled license texts are available on this page.
Copyright contact: gcdwscn@gmail.com

“CATONE is an independent project derived from the open-source FlClash project and is not an official FlClash version. Copyright and related rights in the original FlClash project belong to its original author and respective rights holders. This project retains the original copyright notices and license obligations.”

This build only updates About-page project information and build metadata. It does not include a CATONE protocol engine and does not modify the Mihomo kernel.''',
    );
    await dialogs.showAlert(
      title: _localeText(
        context,
        zh: 'CATONE 版本与开源致谢',
        en: 'CATONE version and open-source credits',
      ),
      message: TextSpan(text: message),
    );
  }

  Future<void> _showThirdPartyLicenses(BuildContext context) async {
    final sections = <String>[];
    await for (final entry in LicenseRegistry.licenses) {
      final packages = entry.packages.toList()..sort();
      if (packages.isEmpty) continue;
      final licenseText = entry.paragraphs.map((p) => p.text).join('\n\n');
      sections.add('${packages.join(', ')}\n\n$licenseText');
    }
    final message = sections.isEmpty
        ? _localeText(
            context,
            zh: '当前运行环境未注册可显示的第三方许可证文本。',
            en: 'No third-party license texts are registered in this runtime.',
          )
        : sections.join('\n\n────────────────────\n\n');
    await dialogs.showAlert(
      title: _localeText(
        context,
        zh: '第三方依赖许可证',
        en: 'Third-party dependency licenses',
      ),
      message: TextSpan(text: message),
    );
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final appLocalizations = context.appLocalizations;
    final isLoading = ref.watch(loadingProvider(LoadingTag.checkUpdate));
    final badgeRowHeight = _GlyphBadge.rowHeightOf(context);
    return Scaffold(
      isLoading: isLoading,
      title: appLocalizations.about,
      body: ListView(
        padding: context.listInsets.page().copyWith(
          top: context.contentTopPadding,
          bottom: 32 + context.bottomInset,
        ),
        children: [
          _AboutHero(
            isCheckingUpdate: isLoading,
            onCheckUpdate: () {
              _checkUpdate(context, ref);
            },
            onEnterDeveloperMode: () {
              ref
                  .read(appSettingProvider.notifier)
                  .update((state) => state.copyWith(developerMode: true));
              dialogs.showBanner(
                appLocalizations.developerModeEnableTip,
                level: BannerLevel.success,
              );
            },
          ),
          const SizedBox(height: 8),
          generateSection(
            title: appLocalizations.update,
            items: [
              ConfigToggleItem(
                leading: const _GlyphBadge(glyph: AppGlyphs.autoCheckUpdate),
                minHeight: badgeRowHeight,
                title: (l) => l.autoCheckUpdate,
                selector: appSettingProvider.select(
                  (state) => state.autoCheckUpdate,
                ),
                onChanged: (ref, value) => ref
                    .read(appSettingProvider.notifier)
                    .update((state) => state.copyWith(autoCheckUpdate: value)),
              ),
              ConfigOptionsItem<UpdateChannel>(
                leading: const _GlyphBadge(glyph: AppGlyphs.updateChannel),
                minHeight: badgeRowHeight,
                title: (l) => l.updateChannel,
                options: UpdateChannel.values,
                textBuilder: (channel) => channel.label,
                selector: appSettingProvider.select(
                  (state) => state.updateChannel,
                ),
                onChanged: (ref, value) => ref
                    .read(appSettingProvider.notifier)
                    .update((state) => state.copyWith(updateChannel: value)),
              ),
            ],
          ),
          generateSection(
            title: _localeText(
              context,
              zh: 'CATONE 项目资料',
              en: 'CATONE project information',
            ),
            items: [
              ListItem(
                leading: const _GlyphBadge(glyph: AppGlyphs.code),
                minTileHeight: badgeRowHeight,
                title: Text(
                  _localeText(
                    context,
                    zh: '版本、协议与开源致谢',
                    en: 'Version, protocol and open-source credits',
                  ),
                ),
                subtitle: Text(
                  _localeText(
                    context,
                    zh: 'CATONE 开发构建 · CATONE Protocol 尚未实现 · Mihomo 1.10.0',
                    en: 'CATONE development build · Protocol not implemented · Mihomo 1.10.0',
                  ),
                  maxLines: 2,
                  overflow: TextOverflow.ellipsis,
                ),
                trailing: const GlyphIcon(AppGlyphs.openExternal),
                onTap: () => _showOpenSourceInfo(context),
              ),
              ListItem(
                leading: const _GlyphBadge(glyph: AppGlyphs.code),
                minTileHeight: badgeRowHeight,
                title: Text(
                  _localeText(
                    context,
                    zh: '第三方依赖许可证',
                    en: 'Third-party dependency licenses',
                  ),
                ),
                subtitle: Text(
                  _localeText(
                    context,
                    zh: '查看随应用注册的许可证文本',
                    en: 'View license texts registered by this application',
                  ),
                ),
                trailing: const GlyphIcon(AppGlyphs.openExternal),
                onTap: () => _showThirdPartyLicenses(context),
              ),
            ],
          ),
          generateSection(
            title: appLocalizations.more,
            items: [
              _buildLinkItem(
                glyph: AppGlyphs.code,
                title: appLocalizations.project,
                url: 'https://github.com/yy20131420',
                label: 'github.com/yy20131420 · GitHub profile',
              ),
              _buildLinkItem(
                glyph: AppGlyphs.code,
                title: _localeText(
                  context,
                  zh: 'FlClash 原项目',
                  en: 'FlClash upstream project',
                ),
                url: 'https://github.com/chen08209/FlClash',
                label: 'github.com/chen08209/FlClash',
              ),
              _buildLinkItem(
                glyph: AppGlyphs.cpu,
                title: appLocalizations.core,
                url: 'https://github.com/chen08209/Clash.Meta/tree/FlClash',
                label: 'Mihomo 1.10.0 · pinned commit fea29264',
              ),
              _buildLinkItem(
                glyph: AppGlyphs.code,
                title: _localeText(
                  context,
                  zh: 'FlClash 原项目 Releases',
                  en: 'FlClash upstream releases',
                ),
                url: 'https://github.com/chen08209/FlClash/releases',
                label: 'github.com/chen08209/FlClash/releases',
              ),
              _buildLinkItem(
                glyph: AppGlyphs.send,
                title: 'Telegram',
                url: 'https://t.me/FlClash',
                label: 't.me/FlClash',
              ),
            ],
          ),
          generateSection(
            title: _localeText(
              context,
              zh: 'FlClash 原项目贡献者',
              en: 'FlClash upstream contributors',
            ),
            items: [
              for (final contributor in _contributors)
                ListItem(
                  leading: Container(
                    width: 40,
                    height: 40,
                    foregroundDecoration: BoxDecoration(
                      shape: BoxShape.circle,
                      image: DecorationImage(
                        image: AssetImage(contributor.avatar),
                        fit: BoxFit.cover,
                      ),
                    ),
                    decoration: BoxDecoration(
                      shape: BoxShape.circle,
                      color: context.colorScheme.primaryContainer,
                    ),
                  ),
                  title: Text(contributor.name),
                  subtitle: Text(appLocalizations.appIconDesign),
                ),
            ],
          ),
        ],
      ),
    );
  }
}

class _AboutHero extends StatelessWidget {
  final bool isCheckingUpdate;
  final VoidCallback onCheckUpdate;
  final VoidCallback onEnterDeveloperMode;

  const _AboutHero({
    required this.isCheckingUpdate,
    required this.onCheckUpdate,
    required this.onEnterDeveloperMode,
  });

  static const _logoSize = 96.0;
  static const _logoInset = 14.0;

  @override
  Widget build(BuildContext context) {
    final colorScheme = context.colorScheme;
    final appLocalizations = context.appLocalizations;
    return Padding(
      padding: context.listInsets.page(top: infoSectionSpacing),
      child: Column(
        children: [
          _DeveloperModeDetector(
            onEnterDeveloperMode: onEnterDeveloperMode,
            child: DecoratedBox(
              decoration: ShapeDecoration(
                color: context.raisedSurfaceLevel.colorOf(colorScheme),
                shape: AppShape.all(AppCorner.fit(_logoSize)),
              ),
              child: Padding(
                padding: const EdgeInsets.all(_logoInset),
                child: Image.asset(
                  'assets/images/icon.png',
                  width: _logoSize - _logoInset * 2,
                  height: _logoSize - _logoInset * 2,
                ),
              ),
            ),
          ),
          const SizedBox(height: 20),
          Text(
            'CATONE',
            style: AppTextStyle.title2.of(context, emphasized: true),
          ),
          const SizedBox(height: 10),
          Wrap(
            spacing: 8,
            runSpacing: 8,
            alignment: WrapAlignment.center,
            children: [
              _Pill(
                label: _localeText(
                  context,
                  zh: 'CATONE 开发构建',
                  en: 'CATONE development build',
                ),
                color: colorScheme.primary,
                foregroundColor: colorScheme.onPrimary,
              ),
              _Pill(
                label: installedVersionLabel(globalState.packageInfo.version),
                color: context.raisedSurfaceLevel.colorOf(colorScheme),
                foregroundColor: colorScheme.onSurfaceVariant,
              ),
              _Pill(
                label: 'GPL-3.0',
                color: context.raisedSurfaceLevel.colorOf(colorScheme),
                foregroundColor: colorScheme.onSurfaceVariant,
              ),
            ],
          ),
          const SizedBox(height: 16),
          ConstrainedBox(
            constraints: const BoxConstraints(maxWidth: 420),
            child: Text(
              _localeText(
                context,
                zh: 'CATONE 是基于 FlClash v0.9.5 的独立开源衍生项目，并非 FlClash 官方版本。当前构建只更新项目资料，CATONE 自研协议尚未集成。',
                en: 'CATONE is an independent open-source derivative based on FlClash v0.9.5, not an official FlClash version. This build updates project information only; the CATONE protocol is not integrated.',
              ),
              textAlign: TextAlign.center,
              style: AppTextStyle.subheadline
                  .of(context)
                  .copyWith(color: colorScheme.onSurfaceVariant, height: 1.5),
            ),
          ),
          const SizedBox(height: 20),
          TonalButton(
            size: TonalButtonSize.bar,
            glyph: AppGlyphs.sync,
            label: appLocalizations.checkUpdate,
            onPressed: isCheckingUpdate ? null : onCheckUpdate,
          ),
        ],
      ),
    );
  }
}

class _Pill extends StatelessWidget {
  final String label;
  final Color color;
  final Color foregroundColor;

  const _Pill({
    required this.label,
    required this.color,
    required this.foregroundColor,
  });

  @override
  Widget build(BuildContext context) {
    return DecoratedBox(
      decoration: ShapeDecoration(color: color, shape: AppShape.full),
      child: Padding(
        padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 4),
        child: Text(
          label,
          style: AppTextStyle.caption1
              .of(context, emphasized: true)
              .copyWith(color: foregroundColor),
        ),
      ),
    );
  }
}

class _GlyphBadge extends StatelessWidget {
  final Glyph glyph;

  const _GlyphBadge({required this.glyph});

  /// A row with a subtitle stands this tall around the badge, so a row
  /// without one takes the height too to keep the same margins.
  static double rowHeightOf(BuildContext context) =>
      MeasureScope.of(context).listTwoLineRowHeight(ListTextScope.of(context));

  @override
  Widget build(BuildContext context) {
    final colorScheme = context.colorScheme;
    return DecoratedBox(
      decoration: ShapeDecoration(
        color: context.raisedSurfaceLevel.colorOf(colorScheme),
        shape: AppShape.md,
      ),
      child: SizedBox.square(
        dimension: 40,
        child: Center(
          child: GlyphIcon(
            glyph,
            size: 20,
            color: colorScheme.onSurfaceVariant,
          ),
        ),
      ),
    );
  }
}

class _DeveloperModeDetector extends StatefulWidget {
  final Widget child;
  final VoidCallback onEnterDeveloperMode;

  const _DeveloperModeDetector({
    required this.child,
    required this.onEnterDeveloperMode,
  });

  @override
  State<_DeveloperModeDetector> createState() => _DeveloperModeDetectorState();
}

class _DeveloperModeDetectorState extends State<_DeveloperModeDetector> {
  int _counter = 0;
  Timer? _timer;

  void _handleTap() {
    _counter++;
    if (_counter >= 5) {
      widget.onEnterDeveloperMode();
      _resetCounter();
    } else {
      _timer?.cancel();
      _timer = Timer(const Duration(seconds: 1), _resetCounter);
    }
  }

  void _resetCounter() {
    _counter = 0;
    _timer?.cancel();
    _timer = null;
  }

  @override
  void dispose() {
    _timer?.cancel();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    return GestureDetector(onTap: _handleTap, child: widget.child);
  }
}
