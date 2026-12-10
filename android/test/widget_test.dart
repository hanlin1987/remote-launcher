import 'package:flutter_test/flutter_test.dart';
import 'package:provider/provider.dart';

import 'package:remote_launcher_android/main.dart';
import 'package:remote_launcher_android/state/host_state_controller.dart';

void main() {
  testWidgets('app shows host list', (WidgetTester tester) async {
    await tester.pumpWidget(
      ChangeNotifierProvider(
        create: (_) => HostStateController(),
        child: const RemoteLauncherApp(),
      ),
    );
    await tester.pump();

    expect(find.text('远程启动'), findsOneWidget);
    expect(find.text('还没有添加电脑'), findsOneWidget);
  });
}
