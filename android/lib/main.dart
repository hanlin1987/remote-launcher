import 'package:flutter/material.dart';
import 'package:provider/provider.dart';

import 'state/host_state_controller.dart';
import 'ui/host_list_page.dart';
import 'ui/theme.dart';

void main() {
  runApp(
    ChangeNotifierProvider(
      create: (_) => HostStateController(),
      child: const RemoteLauncherApp(),
    ),
  );
}

class RemoteLauncherApp extends StatelessWidget {
  const RemoteLauncherApp({super.key});

  @override
  Widget build(BuildContext context) {
    return MaterialApp(
      title: '远程启动',
      debugShowCheckedModeBanner: false,
      theme: appTheme(),
      home: const HostListPage(),
    );
  }
}
