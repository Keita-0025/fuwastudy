module.exports = {
  forbidden: [
    {
      name: 'no-circular',
      severity: 'error',
      comment: 'Circular dependencies are prohibited across apps/web.',
      from: {},
      to: {
        circular: true,
      },
    },
    {
      name: 'domain-is-pure',
      severity: 'error',
      comment:
        'src/domain must remain pure and cannot import UI, lib, entrypoints, or external packages.',
      from: {
        path: '^src/domain/',
      },
      to: {
        pathNot: '^src/(domain|types)/',
      },
    },
    {
      name: 'domain-no-external-modules',
      severity: 'error',
      comment:
        'src/domain must not depend on external npm packages such as react, framer-motion, or lucide-react.',
      from: {
        path: '^src/domain/',
      },
      to: {
        dependencyTypes: ['npm', 'npm-dev', 'npm-optional', 'npm-peer', 'core'],
      },
    },
    {
      name: 'lib-cannot-import-components-or-app',
      severity: 'error',
      comment: 'src/lib must not depend on UI components or App entrypoint.',
      from: {
        path: '^src/lib/',
      },
      to: {
        path: '^src/(components/|App\\.tsx$|main\\.tsx$)',
      },
    },
    {
      name: 'no-barrel-index',
      severity: 'error',
      comment: 'Barrel index.ts/index.tsx files are prohibited.',
      from: {},
      to: {
        path: '^src/.*/index\\.(ts|tsx)$',
      },
    },
  ],
  options: {
    doNotFollow: {
      path: 'node_modules',
    },
    tsPreCompilationDeps: true,
    tsConfig: {
      fileName: 'tsconfig.json',
    },
    enhancedResolveOptions: {
      exportsFields: ['exports'],
      conditionNames: ['import', 'require', 'node', 'default', 'types'],
      mainFields: ['module', 'main', 'types', 'typings'],
    },
  },
};
